export interface SharedProps {
    name: string;
    /** Whether passwords sign people in; off, only OIDC does. */
    passwords: boolean;
    user?: { id: number; name: string; email: string; admin: boolean };
    errors: Record<string, string>;
    [key: string]: unknown;
}

/** One page of a list, as the server's paginator sends it. */
export interface Paged<T> {
    data: T[];
    current_page: number;
    last_page: number;
    from: number | null;
    to: number | null;
    total: number;
    prev_page_url: string | null;
    next_page_url: string | null;
}
