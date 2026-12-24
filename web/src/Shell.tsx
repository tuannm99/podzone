import { AppShellLayout, useAuth, useHasRole, type ShellNavItem } from "@metap/platform-ui";
import { Navigate, Outlet } from "react-router-dom";
import { StoresProvider } from "./stores";
import { useText } from "./useText";

/** The pages of a signed-in person. The menu hides what the server would refuse anyway. */
export function Shell() {
  const text = useText();
  const { status } = useAuth();
  const isAdmin = useHasRole("admin");
  if (status === "unknown") return null;
  if (status === "anonymous") return <Navigate to="/login" replace />;

  const group = text("settings");
  const items: ShellNavItem[] = [
    { to: "/", label: text("overview") },
    { to: "/records/pod.orders", label: text("orders"), entity: "pod.orders" },
    { to: "/records/pod.fulfillments", label: text("fulfillments"), entity: "pod.fulfillments" },
    { to: "/hand-over", label: text("handOver"), entity: "pod.order_contacts" },
    { to: "/settle", label: text("payPartners"), entity: "pod.order_contacts" },
    { to: "/reports", label: text("reports"), entity: "pod.orders" },
    { to: "/records/pod.products", label: text("products"), entity: "pod.products" },
    { to: "/records/pod.stores", label: text("stores"), entity: "pod.stores" },
    { to: "/records/pod.partners", label: text("partners"), entity: "pod.partners" },
  ];
  if (isAdmin) {
    items.push(
      { to: "/admin/users", label: text("members"), group },
      { to: "/admin/roles", label: text("roles"), group },
      { to: "/admin/policies", label: text("permissions"), group },
      { to: "/admin/workspace", label: text("workspace"), group },
    );
  }
  return (
    <AppShellLayout brand="Podzone" navItems={items}>
      <StoresProvider>
        <Outlet />
      </StoresProvider>
    </AppShellLayout>
  );
}
