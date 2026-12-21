/**
 * One level of settings, and its pages, which the page shows as tabs under its
 * title: Admin is the instance's, Account the person's. Each level is also a
 * tab in the top bar.
 */
export interface Section {
    label: string;
    /** `password` pages show only while passwords sign people in. */
    links: { href: string; label: string; password?: boolean }[];
}

export const accountSection: Section = {
    label: 'Account',
    links: [
        { href: '/account', label: 'Profile' },
        { href: '/account/password', label: 'Password', password: true },
    ],
};

export const adminSection: Section = {
    label: 'Admin',
    links: [
        { href: '/admin/users', label: 'Users' },
        { href: '/admin/sso', label: 'SSO' },
    ],
};
