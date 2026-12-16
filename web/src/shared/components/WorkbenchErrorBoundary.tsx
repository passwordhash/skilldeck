import { Component } from "react";
import type { ErrorInfo, ReactNode } from "react";
import { StatusState } from "@/shared/components/StatusState";

interface WorkbenchErrorBoundaryProps {
  children: ReactNode;
  resetKey: string;
}

interface WorkbenchErrorBoundaryState {
  errorMessage: string | null;
}

export class WorkbenchErrorBoundary extends Component<
  WorkbenchErrorBoundaryProps,
  WorkbenchErrorBoundaryState
> {
  public constructor(props: WorkbenchErrorBoundaryProps) {
    super(props);
    this.state = { errorMessage: null };
  }

  public static getDerivedStateFromError(error: Error): WorkbenchErrorBoundaryState {
    return { errorMessage: error.message || "Unexpected rendering failure" };
  }

  public componentDidCatch(error: Error, info: ErrorInfo): void {
    console.error("WorkbenchErrorBoundary caught error", error, info);
  }

  public componentDidUpdate(prevProps: WorkbenchErrorBoundaryProps): void {
    if (prevProps.resetKey !== this.props.resetKey && this.state.errorMessage) {
      this.setState({ errorMessage: null });
    }
  }

  private handleReset = (): void => {
    this.setState({ errorMessage: null });
  };

  public render(): ReactNode {
    if (this.state.errorMessage) {
      return (
        <div className="p-6">
          <StatusState
            variant="error"
            title="Screen failed to render"
            description={this.state.errorMessage}
            actionLabel="Try again"
            onAction={this.handleReset}
          />
        </div>
      );
    }

    return this.props.children;
  }
}
