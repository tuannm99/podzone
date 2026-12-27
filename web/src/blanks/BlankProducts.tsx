import {
  AccountSecurityPage,
  AppShellLayout,
  GeneratedForm,
  GeneratedList,
  RolesAdminPage,
  useAuth,
  useHasRole,
  useNavigationAdapter,
  UsersAdminPage,
  type ShellNavItem,
} from "@metap/platform-ui";
import { EmptyState } from "@metap/ui";
import { Shirt, Users } from "lucide-react";
import { Navigate, Outlet, Route, Routes, useParams } from "react-router-dom";
import { useText } from "../useText";
import { BlankProductPage } from "./BlankProductPage";
import { HIDDEN } from "./hidden";
import { PRODUCTS } from "./product";
import { ToLogin } from "../pages/ToLogin";
import { useBlankText } from "./texts";

/** The pages for people of the platform, see docs/09-pzep/PZEP-0071-page-for-blank-products.md. */
export default function BlankProducts() {
  const text = useText();
  return (
    <Routes>
      <Route element={<Shell />}>
        <Route index element={<Navigate to={`/records/${PRODUCTS}`} replace />} />
        <Route path={`/records/${PRODUCTS}`} element={<GeneratedList entityName={PRODUCTS} />} />
        <Route path={`/records/${PRODUCTS}/new`} element={<EditPage />} />
        <Route path={`/records/${PRODUCTS}/:id`} element={<BlankProductPage />} />
        <Route path={`/records/${PRODUCTS}/:id/edit`} element={<EditPage />} />
        <Route path="/admin/users" element={<UsersAdminPage />} />
        <Route path="/admin/roles" element={<RolesAdminPage />} />
        <Route path="/account/security" element={<AccountSecurityPage />} />
        <Route path="*" element={<EmptyState title={text("pageNotFound")} />} />
      </Route>
    </Routes>
  );
}

function Shell() {
  const text = useBlankText();
  const { status } = useAuth();
  const isAdmin = useHasRole("admin");
  if (status === "unknown") return null;
  if (status === "anonymous") return <ToLogin />;
  const items: ShellNavItem[] = [
    { to: `/records/${PRODUCTS}`, label: text("blankProducts"), icon: <Shirt /> },
  ];
  if (isAdmin) {
    items.push({
      to: "/admin/users",
      label: text("users"),
      group: text("settings"),
      icon: <Users />,
    });
  }
  return (
    <AppShellLayout brand="Podzone" navItems={items}>
      <Outlet />
    </AppShellLayout>
  );
}

function EditPage() {
  const { id } = useParams();
  const nav = useNavigationAdapter();
  return (
    <GeneratedForm
      key={id}
      entityName={PRODUCTS}
      recordId={id}
      hiddenFields={HIDDEN}
      onSaved={(record) => nav.navigate(nav.toRecordDetail(PRODUCTS, record.id))}
    />
  );
}
