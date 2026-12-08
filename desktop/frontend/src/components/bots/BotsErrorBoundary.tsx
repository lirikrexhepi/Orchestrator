import React from 'react';

interface BotsErrorBoundaryProps {
  isLight: boolean;
  onExitBots: () => void;
  children: React.ReactNode;
}

interface BotsErrorBoundaryState {
  error: Error | null;
}

export class BotsErrorBoundary extends React.Component<
  BotsErrorBoundaryProps,
  BotsErrorBoundaryState
> {
  state: BotsErrorBoundaryState = { error: null };

  static getDerivedStateFromError(error: Error): BotsErrorBoundaryState {
    return { error };
  }

  componentDidCatch(error: Error, info: React.ErrorInfo) {
    console.error('[BotsErrorBoundary]', error, info.componentStack);
  }

  render() {
    if (!this.state.error) {
      return this.props.children;
    }

    const { isLight, onExitBots } = this.props;
    const fg = isLight ? 'text-black/90' : 'text-white/90';
    const muted = isLight ? 'text-black/50' : 'text-white/45';

    return (
      <div className="flex-1 min-h-0 flex items-center justify-center p-8">
        <div className="max-w-[420px] w-full space-y-3 text-center">
          <div className={`text-[14px] font-medium ${fg}`}>
            Bot Mode ran into a render error
          </div>
          <div className={`text-[12px] font-mono break-words ${muted}`}>
            {this.state.error.message || 'Unexpected UI error'}
          </div>
          <div className="flex items-center justify-center gap-4 pt-2 text-[12px]">
            <button
              type="button"
              onClick={() => this.setState({ error: null })}
              className={`font-medium cursor-pointer transition-opacity hover:opacity-75 ${fg}`}
            >
              Retry
            </button>
            <button
              type="button"
              onClick={() => {
                this.setState({ error: null });
                onExitBots();
              }}
              className={`cursor-pointer transition-colors ${muted} hover:text-white/80`}
            >
              Return to Agents
            </button>
          </div>
        </div>
      </div>
    );
  }
}
