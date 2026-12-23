import { entityLabelOverrides, i18n } from "@metap/platform-ui";

/** The texts of this app, next to those of platform-ui. The server sends labels in English. */
const en = {
  workspaceName: "Workspace name",
  address: "Address",
  addressHint: "3 to 40 letters a to z, digits and dashes. It cannot be changed here later.",
  yourName: "Your name",
  email: "Email",
  password: "Password",
  signUpTitle: "Make a workspace",
  signUp: "Sign up",
  signUpSent: "We sent a link to {{email}}. Open it to finish.",
  haveWorkspace: "I have a workspace",
  noWorkspace: "Make a new workspace",
  openTitle: "Open your workspace",
  openHint: "Each workspace has an address of its own.",
  open: "Open",
  verifying: "Making your workspace. This can take some seconds.",
  verifyFailed: "The link did not work",
  failed: "Something went wrong. Try again.",
  notFoundTitle: "There is no workspace at this address",
  pageNotFound: "This page does not exist",
  stores: "Stores",
  partners: "Partners",
  settings: "Settings",
  members: "Members",
  roles: "Roles",
  permissions: "Permissions",
  workspace: "Workspace",
  storeRoles: "Roles in stores",
  storeRolesHint: "Work only in the store that is picked. The person also needs the role Member.",
  addStore: "Add a store",
};

const vi: typeof en = {
  workspaceName: "Tên workspace",
  address: "Địa chỉ",
  addressHint: "3 đến 40 ký tự gồm a-z, số và dấu gạch ngang. Sau này không đổi được ở đây.",
  yourName: "Tên của bạn",
  email: "Email",
  password: "Mật khẩu",
  signUpTitle: "Tạo workspace",
  signUp: "Đăng ký",
  signUpSent: "Đã gửi một liên kết tới {{email}}. Mở liên kết đó để hoàn tất.",
  haveWorkspace: "Tôi đã có workspace",
  noWorkspace: "Tạo workspace mới",
  openTitle: "Mở workspace của bạn",
  openHint: "Mỗi workspace có một địa chỉ riêng.",
  open: "Mở",
  verifying: "Đang tạo workspace, có thể mất vài giây.",
  verifyFailed: "Liên kết không dùng được",
  failed: "Có lỗi xảy ra. Hãy thử lại.",
  notFoundTitle: "Không có workspace nào ở địa chỉ này",
  pageNotFound: "Trang này không tồn tại",
  stores: "Store",
  partners: "Đối tác",
  settings: "Cài đặt",
  members: "Thành viên",
  roles: "Vai trò",
  permissions: "Phân quyền",
  workspace: "Workspace",
  storeRoles: "Vai trò theo store",
  storeRolesHint: "Chỉ có hiệu lực trong store được chọn. Người này cũng cần vai trò Member.",
  addStore: "Thêm store",
};

i18n.addResourceBundle("en", "translation", { podzone: en }, true);
i18n.addResourceBundle("vi", "translation", { podzone: vi }, true);

entityLabelOverrides.vi = {
  ...entityLabelOverrides.vi,
  "pod.stores": {
    entity: "Store",
    fields: { name: "Tên", description: "Mô tả", status: "Trạng thái" },
    transitions: { activate: "Kích hoạt", deactivate: "Ngừng", reactivate: "Kích hoạt lại" },
  },
  "pod.partners": {
    entity: "Đối tác",
    fields: {
      partnerCode: "Mã",
      name: "Tên",
      partnerType: "Loại",
      contactName: "Người liên hệ",
      contactEmail: "Email liên hệ",
      notes: "Ghi chú",
      supportedProductTypes: "Loại sản phẩm",
      supportedRegions: "Khu vực",
      slaDays: "Thời hạn xử lý (ngày)",
      routingPriority: "Độ ưu tiên",
      baseFulfillmentCost: "Chi phí xử lý cơ bản",
      shippingCostRules: "Phí vận chuyển",
      status: "Trạng thái",
    },
    transitions: { activate: "Kích hoạt", deactivate: "Ngừng" },
  },
};

/** A key of this app. */
export type Text = keyof typeof en;
