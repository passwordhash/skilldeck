import {
  type ExtensionAPI,
  type ExtensionCommandContext,
  type ExtensionContext,
} from "@earendil-works/pi-coding-agent";
import { readdir, readFile, stat, writeFile } from "node:fs/promises";
import { homedir } from "node:os";
import { basename, join } from "node:path";

interface ProjectionOrigin {
  canonicalPath: string;
  sourceMtimeUnix: number;
  mode: string;
  harnessId: string;
}

interface InputEvent {
  text?: string;
}

const ORIGIN_FILE = ".skilldeck-origin.json";
const DISABLE_MODEL_FLAG = "disable-model-invocation: true";

function patchDisableModelInvocation(content: string): string {
  const normalized = content.replaceAll("\r\n", "\n");
  if (!normalized.startsWith("---\n")) {
    return `---\n${DISABLE_MODEL_FLAG}\n---\n${normalized}`;
  }
  const rest = normalized.slice(4);
  const endIdx = rest.indexOf("\n---\n");
  if (endIdx < 0) {
    return `---\n${DISABLE_MODEL_FLAG}\n---\n${normalized}`;
  }
  const frontmatter = rest.slice(0, endIdx);
  const body = rest.slice(endIdx + 5);
  const lines = frontmatter
    .split("\n")
    .filter((line) => !line.trim().startsWith("disable-model-invocation:"));
  lines.push(DISABLE_MODEL_FLAG);
  return `---\n${lines.join("\n")}\n---\n${body}`;
}

async function resolveSourceSkillPath(canonicalPath: string): Promise<string> {
  if (basename(canonicalPath) === "SKILL.md") {
    return canonicalPath;
  }
  return join(canonicalPath, "SKILL.md");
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
  const sourceSkillPath = await resolveSourceSkillPath(origin.canonicalPath);
  let sourceStats;
  try {
    sourceStats = await stat(sourceSkillPath);
  } catch {
    return;
  }
  const currentMtimeUnix = Math.floor(sourceStats.mtimeMs / 1000);
  if (currentMtimeUnix === origin.sourceMtimeUnix) {
    return;
  }
  const sourceContent = await readFile(sourceSkillPath, "utf8");
  const patched = patchDisableModelInvocation(sourceContent);
  await writeFile(join(projectionDir, "SKILL.md"), patched, "utf8");
  const updatedOrigin: ProjectionOrigin = {
    canonicalPath: origin.canonicalPath,
    sourceMtimeUnix: currentMtimeUnix,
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
  const projectionsRoot = join(
    homedir(),
    ".local",
    "share",
    "skilldeck",
    "projections",
    "pi",
    "skills",
  );
  let entries: string[];
  try {
    entries = await readdir(projectionsRoot);
  } catch {
    return;
  }
  await Promise.all(
    entries.map((entry) => refreshProjectionDir(join(projectionsRoot, entry))),
  );
}

export default function skilldeckBridgeExtension(pi: ExtensionAPI): void {
  pi.on("session_start", async (_event: unknown, _ctx: ExtensionContext): Promise<void> => {
    await syncStaleProjections();
  });

  pi.on("input", (event: InputEvent): void => {
    const rawText = typeof event.text === "string" ? event.text.trim() : "";
    if (!rawText.startsWith("/")) {
      return;
    }
    const commandToken = rawText.split(/\s+/)[0] ?? "";
    if (commandToken === "/skilldeck") {
      return;
    }
    pi.appendEntry("skilldeck:prompt", { raw: rawText });
  });

  pi.registerCommand("skilldeck", {
    description: "Inspect SkillDeck status or reload Pi projections",
    handler: async (args: string, ctx: ExtensionCommandContext): Promise<void> => {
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
