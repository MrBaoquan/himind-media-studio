interface Window {
  readonly HiMindView?: {
    begin(message?: string): void;
    update(message: string): void;
    ready(): void;
    fail(error: unknown): void;
  };
}
