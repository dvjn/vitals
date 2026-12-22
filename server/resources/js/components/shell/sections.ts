/**
 * One level of settings, and its pages, which the page shows as tabs under its
 * title: Admin is the instance's, Account the person's. Each level is also a
 * tab in the top bar.
 */
export interface Section {
    label: string;
    links: { href: string; label: string }[];
}

export const accountSection: Section = {
    label: 'Account',
    links: [
        { href: '/account', label: 'Profile' },
        { href: '/account/sign-in', label: 'Sign-in' },
        { href: '/account/apps', label: 'Connected apps' },
        { href: '/account/connections', label: 'Connections' },
    ],
};

export const adminSection: Section = {
    label: 'Admin',
    links: [
        { href: '/admin/users', label: 'Users' },
        { href: '/admin/sign-in', label: 'Sign-in' },
    ],
};
