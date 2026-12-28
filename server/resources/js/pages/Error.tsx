interface Props {
    error: {
        status: number;
        message: string;
    };
}

export default function Error({ error }: Props) {
    return (
        <main className="flex min-h-screen flex-col items-center justify-center gap-2 p-4 text-center">
            <span className="type-display text-8xl text-accent-text">{error.status}</span>
            <p className="type-label">{error.message}</p>
        </main>
    );
}
