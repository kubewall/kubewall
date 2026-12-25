const normalizeBasePath = (value: string): string => {
  const trimmed = value.trim().replace(/\/+$/, '');
  if (!trimmed || trimmed === '/') {
    return '';
  }
  return trimmed.startsWith('/') ? trimmed : `/${trimmed}`;
};

const readBasePath = (): string => {
  if (typeof document === 'undefined') {
    return '';
  }
  // The backend sets the <base> element when the app is served below a path
  // prefix. Resolving it against the current document also handles the relative
  // base Vite uses during development.
  if (!document.querySelector('base')) {
    return '';
  }
  return normalizeBasePath(new URL(document.baseURI).pathname);
};

// Prefix the server is mounted under, without a trailing slash: "" at the root
// or e.g. "/kubewall" behind a reverse proxy.
export const BASE_PATH = readBasePath();

export const appRoot = (): string => `${BASE_PATH}/`;

export const appPath = (path: string): string => {
  if (!path) {
    return appRoot();
  }
  const normalized = path.startsWith('/') ? path : `/${path}`;
  return `${BASE_PATH}${normalized}`;
};

// Router state pathnames include the router basepath. Strip it before reading
// route segments such as the kubeconfig name from a pathname.
export const stripBasePath = (pathname: string): string => {
  if (!BASE_PATH) {
    return pathname;
  }
  if (pathname === BASE_PATH) {
    return '/';
  }
  if (pathname.startsWith(`${BASE_PATH}/`)) {
    return pathname.slice(BASE_PATH.length);
  }
  return pathname;
};
