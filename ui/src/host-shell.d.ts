interface Window {
  readonly HiMindView?: {
    readonly visible?: boolean;
    onVisibilityChange?(listener: (visible: boolean) => void): () => void;
    setDirty?(value: boolean, source: string): Promise<void>;
    begin(message?: string): void;
    update(message: string): void;
    ready(): void;
    fail(error: unknown): void;
  };
}
