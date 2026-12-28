import {
  AccountSecurityPage,
  PoliciesAdminPage,
  RolesAdminPage,
  UsersAdminPage,
  WorkspaceAdminPage,
  type RoleScope,
} from "@metap/platform-ui";
import { EmptyState } from "@metap/ui";
import { Route, Routes } from "react-router-dom";
import { ApproveDesignsPage } from "./designs/ApproveDesignsPage";
import { ImportOrdersPage } from "./orders/ImportOrdersPage";
import { PayBackPage } from "./orders/PayBackPage";
import { OverviewPage } from "./overview/OverviewPage";
import { EditRecordPage, NewRecordPage, RecordListPage, RecordPage } from "./pages/RecordPages";
import { HandOverPage } from "./partners/HandOverPage";
import { SettlePage } from "./partners/SettlePage";
import { ShippedPage } from "./partners/ShippedPage";
import { ExportProductsPage } from "./products/ExportProductsPage";
import { ImportProductsPage } from "./products/ImportProductsPage";
import { ReportsPage } from "./reports/ReportsPage";
import { Shell } from "./Shell";
import { useText } from "./useText";

/** The pages behind the sign-in. They are a file of their own, as a guest needs none of them. */
export default function Backoffice() {
  const text = useText();
  const inStore: RoleScope = {
    type: "store",
    entity: "pod.stores",
    displayField: "name",
    title: text("storeRoles"),
    description: text("storeRolesHint"),
    label: text("addStore"),
    roles: ["store_manager", "designer", "operator", "viewer"],
  };
  return (
    <Routes>
      <Route element={<Shell />}>
        <Route index element={<OverviewPage />} />
        <Route path="/approve-designs" element={<ApproveDesignsPage />} />
        <Route path="/import-orders" element={<ImportOrdersPage />} />
        <Route path="/export-products" element={<ExportProductsPage />} />
        <Route path="/import-products" element={<ImportProductsPage />} />
        <Route path="/settle" element={<SettlePage />} />
        <Route path="/pay-back" element={<PayBackPage />} />
        <Route path="/reports" element={<ReportsPage />} />
        <Route path="/tracking" element={<ShippedPage />} />
        <Route path="/hand-over" element={<HandOverPage />} />
        <Route path="/records/:entity" element={<RecordListPage />} />
        <Route path="/records/:entity/new" element={<NewRecordPage />} />
        <Route path="/records/:entity/:id" element={<RecordPage />} />
        <Route path="/records/:entity/:id/edit" element={<EditRecordPage />} />
        <Route path="/admin/users" element={<UsersAdminPage roleScopes={[inStore]} />} />
        <Route path="/admin/roles" element={<RolesAdminPage />} />
        <Route path="/admin/policies" element={<PoliciesAdminPage />} />
        <Route path="/admin/workspace" element={<WorkspaceAdminPage />} />
        <Route path="/account/security" element={<AccountSecurityPage />} />
        <Route path="*" element={<EmptyState title={text("pageNotFound")} />} />
      </Route>
    </Routes>
  );
}
