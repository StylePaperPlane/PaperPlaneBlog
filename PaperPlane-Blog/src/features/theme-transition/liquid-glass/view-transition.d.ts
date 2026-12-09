// The project's TypeScript DOM library predates the same-document API.
interface ViewTransition {
    readonly finished: Promise<void>;
    readonly ready: Promise<void>;
    skipTransition(): void;
}

interface Document {
    startViewTransition(update: () => void | Promise<void>): ViewTransition;
}
