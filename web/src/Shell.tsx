import { AppShellLayout, useAuth, useHasRole, type ShellNavItem } from "@metap/platform-ui";
import {
  ChartColumn,
  Factory,
  House,
  Printer,
  Send,
  Settings,
  ShieldCheck,
  Shirt,
  ShoppingCart,
  Store,
  UserCog,
  Undo2,
  Users,
  Wallet,
} from "lucide-react";
import { Outlet } from "react-router-dom";
import { ToLogin } from "./pages/ToLogin";
import { StoresProvider } from "./stores";
import { useText } from "./useText";

/** The pages of a signed-in person. The menu hides what the server would refuse anyway. */
export function Shell() {
  const text = useText();
  const { status } = useAuth();
  const isAdmin = useHasRole("admin");
  if (status === "unknown") return null;
  if (status === "anonymous") return <ToLogin />;

  const selling = text("selling");
  const catalog = text("catalogOfShop");
  const settings = text("settings");
  const items: ShellNavItem[] = [
    { to: "/", label: text("overview"), icon: <House /> },
    {
      to: "/records/pod.orders",
      label: text("orders"),
      entity: "pod.orders",
      group: selling,
      icon: <ShoppingCart />,
    },
    {
      to: "/records/pod.fulfillments",
      label: text("fulfillments"),
      entity: "pod.fulfillments",
      group: selling,
      icon: <Printer />,
    },
    {
      to: "/hand-over",
      label: text("handOver"),
      entity: "pod.order_contacts",
      group: selling,
      icon: <Send />,
    },
    {
      to: "/settle",
      label: text("payPartners"),
      entity: "pod.order_contacts",
      group: selling,
      icon: <Wallet />,
    },
    {
      to: "/pay-back",
      label: text("payBuyers"),
      entity: "pod.refunds",
      group: selling,
      icon: <Undo2 />,
    },
    {
      to: "/reports",
      label: text("reports"),
      entity: "pod.orders",
      group: selling,
      icon: <ChartColumn />,
    },
    {
      to: "/records/pod.products",
      label: text("products"),
      entity: "pod.products",
      group: catalog,
      icon: <Shirt />,
    },
    {
      to: "/records/pod.stores",
      label: text("stores"),
      entity: "pod.stores",
      group: catalog,
      icon: <Store />,
    },
    {
      to: "/records/pod.partners",
      label: text("partners"),
      entity: "pod.partners",
      group: catalog,
      icon: <Factory />,
    },
  ];
  if (isAdmin) {
    items.push(
      { to: "/admin/users", label: text("members"), group: settings, icon: <Users /> },
      { to: "/admin/roles", label: text("roles"), group: settings, icon: <UserCog /> },
      { to: "/admin/policies", label: text("permissions"), group: settings, icon: <ShieldCheck /> },
      { to: "/admin/workspace", label: text("workspace"), group: settings, icon: <Settings /> },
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
