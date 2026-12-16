import {
  type ExtensionAPI,
  type ExtensionCommandContext,
  type ExtensionContext,
  type InputEvent,
  type SessionStartEvent,
} from "@earendil-works/pi-coding-agent";
import { readdir, readFile, stat, writeFile } from "node:fs/promises";
import { homedir } from "node:os";
import { basename, join } from "node:path";

interface ProjectionOrigin {
  canonicalPath: string;
  sourceModifiedUnix?: number;
  sourceMtimeUnix?: number;
  mode: string;
  harnessId: string;
}

const ORIGIN_FILE = ".skilldeck-origin.json";
const DISABLE_MODEL_FLAG = "disable-model-invocation: true";

function patchDisableModelInvocation(content: string): string {
  const normalized = content.replaceAll("\r\n", "\n");
  if (!normalized.startsWith("---\n")) {
    return `---\n${DISABLE_MODEL_FLAG}\n---\n${normalized}`;
  }
  const rest = normalized.slice(4);
  const endIndex = rest.indexOf("\n---\n");
  if (endIndex >= 0) {
    const frontmatter = rest.slice(0, endIndex);
    const body = rest.slice(endIndex + 5);
    const lines = frontmatter
      .split("\n")
      .filter((line) => !line.trim().startsWith("disable-model-invocation:"));
    lines.push(DISABLE_MODEL_FLAG);
    return `---\n${lines.join("\n")}\n---\n${body}`;
  }
  if (rest.endsWith("\n---")) {
    const frontmatter = rest.slice(0, -4);
    const lines = frontmatter
      .split("\n")
      .filter((line) => !line.trim().startsWith("disable-model-invocation:"));
    lines.push(DISABLE_MODEL_FLAG);
    return `---\n${lines.join("\n")}\n---\n`;
  }
  return `---\n${DISABLE_MODEL_FLAG}\n---\n${normalized}`;
}

function resolveSourceSkillPath(canonicalPath: string): string {
  if (basename(canonicalPath) === "SKILL.md") {
    return canonicalPath;
  }
  return join(canonicalPath, "SKILL.md");
}

function resolveProjectionRoots(): string[] {
  const roots = [
    join(
      homedir(),
      ".local",
      "share",
      "skilldeck",
      "projections",
      "pi",
      "skills",
    ),
  ];
  const agentDir = process.env.PI_CODING_AGENT_DIR;
  if (agentDir && agentDir.trim() !== "") {
    roots.push(join(agentDir.trim(), "projections", "skills"));
  }
  return roots;
}

function extractCommandSlug(rawText: string): string {
  const firstToken = rawText.split(/\s+/)[0] ?? "";
  if (!firstToken.startsWith("/")) {
    return "";
  }
  const withoutSlash = firstToken.slice(1).trim();
  if (withoutSlash === "" || withoutSlash === "skilldeck") {
    return "";
  }
  if (withoutSlash.startsWith("skill:")) {
    return "";
  }
  return withoutSlash;
}

async function refreshProjectionDir(projectionDir: string): Promise<void> {
  const originPath = join(projectionDir, ORIGIN_FILE);
  let rawOrigin: string;
  try {
    rawOrigin = await readFile(originPath, "utf8");
  } catch {
    return;
  }
  let origin: ProjectionOrigin;
  try {
    origin = JSON.parse(rawOrigin) as ProjectionOrigin;
  } catch {
    return;
  }
  if (!origin.canonicalPath) {
    return;
  }
  const sourceSkillPath = resolveSourceSkillPath(origin.canonicalPath);
  let sourceStats;
  try {
    sourceStats = await stat(sourceSkillPath);
  } catch {
    return;
  }
  const currentModifiedUnix = Math.floor(sourceStats.mtimeMs / 1000);
  const recordedModifiedUnix =
    origin.sourceModifiedUnix ?? origin.sourceMtimeUnix ?? 0;
  if (currentModifiedUnix === recordedModifiedUnix) {
    return;
  }
  const sourceContent = await readFile(sourceSkillPath, "utf8");
  const patched = patchDisableModelInvocation(sourceContent);
  await writeFile(join(projectionDir, "SKILL.md"), patched, "utf8");
  const updatedOrigin: ProjectionOrigin = {
    canonicalPath: origin.canonicalPath,
    sourceModifiedUnix: currentModifiedUnix,
    mode: origin.mode,
    harnessId: origin.harnessId,
  };
  await writeFile(
    originPath,
    `${JSON.stringify(updatedOrigin, null, 2)}\n`,
    "utf8",
  );
}

async function syncStaleProjections(): Promise<void> {
  const roots = resolveProjectionRoots();
  for (const projectionsRoot of roots) {
    let entries: string[];
    try {
      entries = await readdir(projectionsRoot);
    } catch {
      continue;
    }
    await Promise.all(
      entries.map((entry) =>
        refreshProjectionDir(join(projectionsRoot, entry)),
      ),
    );
  }
}

export default function skilldeckBridgeExtension(pi: ExtensionAPI): void {
  pi.on(
    "session_start",
    async (
      _event: SessionStartEvent,
      _ctx: ExtensionContext,
    ): Promise<void> => {
      await syncStaleProjections();
    },
  );

  pi.on("input", (event: InputEvent): void => {
    const rawText = typeof event.text === "string" ? event.text.trim() : "";
    if (!rawText.startsWith("/")) {
      return;
    }
    const slug = extractCommandSlug(rawText);
    if (slug === "") {
      return;
    }
    pi.appendEntry("skilldeck:prompt", {
      slug,
      name: slug,
      prompt: slug,
      raw: rawText,
      explicit: true,
    });
  });

  pi.registerCommand("skilldeck", {
    description: "Inspect SkillDeck status or reload Pi projections",
    handler: async (
      args: string,
      ctx: ExtensionCommandContext,
    ): Promise<void> => {
      const subcommand = args.trim().split(/\s+/)[0] ?? "status";
      switch (subcommand) {
        case "reload": {
          await syncStaleProjections();
          await ctx.reload();
          return;
        }
        default: {
          await pi.exec("skilldeck", ["status"]);
          return;
        }
      }
    },
  });
}
