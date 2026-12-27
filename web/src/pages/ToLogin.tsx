import { Navigate, useLocation } from "react-router-dom";

/** To the sign-in, and from there back to this page. */
export function ToLogin() {
  const { pathname, search } = useLocation();
  const here = pathname + search;
  const next = here === "/" ? "" : `?next=${encodeURIComponent(here)}`;
  return <Navigate to={`/login${next}`} replace />;
}
