import { entityLabelOverrides, type EntityLabelOverrides } from "@metap/platform-ui";

/** Names of our entities, fields and values. The server sends labels in English, and values as they are stored. */

type Values = Record<string, [en: string, vi: string]>;

const productStatus: Values = {
  draft: ["Draft", "Nháp"],
  active: ["Active", "Đang bán"],
  archived: ["Archived", "Lưu trữ"],
};
const workStatus: Values = {
  queued: ["Queued", "Chờ làm"],
  routing_blocked: ["No partner", "Chưa có đối tác"],
  in_production: ["In production", "Đang sản xuất"],
  shipped: ["Shipped", "Đã gửi"],
  cancelled: ["Cancelled", "Đã huỷ"],
};

/** Values by entity and field, in both languages. */
export const values: Record<string, Record<string, Values>> = {
  "pod.stores": {
    status: {
      draft: ["Draft", "Nháp"],
      active: ["Active", "Hoạt động"],
      inactive: ["Inactive", "Ngừng"],
    },
  },
  "pod.partners": {
    partnerType: {
      print_on_demand: ["Print on demand", "In theo yêu cầu"],
      fulfillment: ["Fulfillment", "Xử lý đơn"],
      dropship_supplier: ["Dropship supplier", "Nhà cung cấp dropship"],
    },
    status: { active: ["Active", "Hoạt động"], inactive: ["Inactive", "Ngừng"] },
  },
  "pod.products": { status: productStatus },
  "pod.variants": { status: productStatus },
  "cat.products": {
    status: {
      draft: ["Draft", "Nháp"],
      published: ["Published", "Đã xuất bản"],
      withdrawn: ["Withdrawn", "Đã gỡ"],
    },
  },
  "pod.orders": {
    status: {
      needs_attention: ["Needs attention", "Cần xử lý"],
      queued: ["Queued", "Chờ làm"],
      in_production: ["In production", "Đang sản xuất"],
      partially_shipped: ["Partially shipped", "Gửi một phần"],
      shipped: ["Shipped", "Đã gửi"],
      cancelled: ["Cancelled", "Đã huỷ"],
    },
    buyerMail: {
      waiting: ["Goes out soon", "Sắp gửi"],
      sent: ["Sent", "Đã gửi"],
      no_address: ["The address cannot get mail", "Địa chỉ không nhận được mail"],
      failed: ["Not sent", "Không gửi được"],
    },
    refundStatus: { owed: ["Owed", "Còn nợ khách"], paid: ["Paid back", "Đã hoàn"] },
    cancelMail: {
      waiting: ["Goes out within minutes", "Sẽ gửi trong vài phút"],
      sent: ["Sent", "Đã gửi"],
      no_address: ["The address cannot get mail", "Địa chỉ không nhận được mail"],
      failed: ["Not sent", "Không gửi được"],
    },
  },
  "pod.refunds": {
    status: { paid: ["Paid", "Đã trả"], taken_back: ["Taken back", "Đã rút lại"] },
    buyerMail: {
      waiting: ["Goes out within minutes", "Sẽ gửi trong vài phút"],
      sent: ["Sent", "Đã gửi"],
      no_address: ["The address cannot get mail", "Địa chỉ không nhận được mail"],
      failed: ["Not sent", "Không gửi được"],
    },
  },
  "pod.checkouts": {
    status: {
      open: ["Not paid", "Chưa trả tiền"],
      paid: ["Paid", "Đã trả tiền"],
      placed: ["Ordered", "Đã thành đơn"],
      stuck: ["Needs attention", "Cần xử lý"],
      ended: ["Not paid in time", "Quá hạn"],
    },
  },
  "pod.fulfillments": {
    status: workStatus,
    blockCode: {
      negative_margin: [
        "every partner that can make it would lose money",
        "đối tác nào làm được cũng đều lỗ",
      ],
      no_partner_profile: ["there is no active partner", "chưa có đối tác nào hoạt động"],
      unsupported_product: [
        "no partner makes this type of product",
        "không đối tác nào làm loại sản phẩm này",
      ],
      unsupported_region: [
        "no partner ships to this country",
        "không đối tác nào giao tới quốc gia này",
      ],
      inactive_partner: ["the partners that could are inactive", "đối tác phù hợp đang ngừng"],
      no_eligible_partner: ["no partner fits", "không có đối tác phù hợp"],
    },
    issueType: {
      artwork_issue: ["Artwork", "Lỗi thiết kế"],
      partner_delay: ["Partner is late", "Đối tác trễ"],
      address_hold: ["Address", "Vướng địa chỉ"],
      reprint_request: ["Reprint", "Yêu cầu in lại"],
    },
    replaceReason: {
      printed_again: ["Printed again", "In lại"],
      other_partner: ["Another partner", "Đổi đối tác"],
    },
    issueStatus: {
      open: ["Open", "Đang mở"],
      escalated: ["Escalated", "Đã báo cấp trên"],
      resolved: ["Resolved", "Đã xong"],
    },
    issueResolution: {
      monitor: ["Wait and see", "Theo dõi"],
      reprint: ["Print again", "In lại"],
      refund: ["Refund", "Hoàn tiền"],
      carrier_claim: ["Claim from the carrier", "Khiếu nại hãng vận chuyển"],
      address_retry: ["Send again", "Giao lại"],
    },
    shipmentStatus: {
      awaiting_label: ["No label yet", "Chưa có nhãn"],
      label_ready: ["Label ready", "Đã có nhãn"],
      in_transit: ["On its way", "Đang giao"],
      delivered: ["Delivered", "Đã giao"],
      delivery_issue: ["Delivery failed", "Giao lỗi"],
    },
    settlementStatus: {
      pending: ["Pending", "Chờ đối soát"],
      reconciled: ["Checked", "Đã đối soát"],
      paid: ["Paid", "Đã trả"],
      disputed: ["Disputed", "Đang tranh chấp"],
    },
    buyerMail: {
      waiting: ["Goes out soon", "Sắp gửi"],
      sent: ["Sent", "Đã gửi"],
      no_address: ["The address cannot get mail", "Địa chỉ không nhận được mail"],
      failed: ["Not sent", "Không gửi được"],
    },
    buyerSms: {
      waiting: ["Goes out within minutes", "Sẽ gửi trong vài phút"],
      sent: ["Sent", "Đã gửi"],
      no_number: ["No mobile number that it can go to", "Không có số di động gửi được"],
      failed: ["Not sent", "Không gửi được"],
    },
  },
};

const product = {
  storeId: "Store",
  title: "Tên",
  description: "Mô tả",
  productType: "Loại sản phẩm",
  currency: "Tiền tệ",
  preferredPartnerId: "Đối tác ưu tiên",
  status: "Trạng thái",
};
const buyer = { customerName: "Người mua", country: "Quốc gia" };

const vi: Record<string, EntityLabelOverrides> = {
  "pod.stores": {
    entity: "Store",
    list: "Store",
    fields: {
      name: "Tên",
      description: "Mô tả",
      shopAddress: "Địa chỉ trang công khai",
      shippingPrices: "Phí giao hàng cho người mua",
      mailWhenOrdered: "Email link xem đơn cho người mua",
      mailWhenShipped: "Email mã vận đơn cho người mua",
      mailWhenCancelled: "Email báo huỷ đơn cho người mua",
      mailWhenPaidBack: "Email báo đã hoàn tiền cho người mua",
      smsWhenShipped: "SMS mã vận đơn cho người mua",
      status: "Trạng thái",
    },
    transitions: { activate: "Kích hoạt", deactivate: "Ngừng", reactivate: "Kích hoạt lại" },
  },
  "pod.partners": {
    entity: "Đối tác",
    list: "Đối tác",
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
  "pod.products": {
    entity: "Sản phẩm",
    list: "Sản phẩm",
    fields: product,
    transitions: {
      activate: "Mở bán",
      withdraw: "Về nháp",
      archive: "Lưu trữ",
      archiveDraft: "Lưu trữ",
      restore: "Khôi phục thành nháp",
    },
    relatedViews: { variants: "Biến thể" },
  },
  "pod.variants": {
    entity: "Biến thể",
    list: "Biến thể",
    fields: {
      storeId: "Store",
      productId: "Sản phẩm",
      sku: "SKU",
      color: "Màu",
      size: "Size",
      baseCost: "Giá vốn",
      retailPrice: "Giá bán",
      status: "Trạng thái",
    },
    transitions: { archive: "Lưu trữ", restore: "Khôi phục" },
  },
  "cat.products": {
    entity: "Sản phẩm trắng",
    list: "Sản phẩm trắng",
    fields: {
      key: "Mã",
      name: "Tên",
      productType: "Loại sản phẩm",
      source: "Người làm ảnh",
      license: "Vì sao được dùng ảnh",
      status: "Trạng thái",
      publishedAt: "Xuất bản lúc",
    },
  },
  "pod.orders": {
    entity: "Đơn hàng",
    list: "Đơn hàng",
    fields: {
      ...buyer,
      storeId: "Store",
      title: "Sản phẩm",
      status: "Trạng thái",
      pieces: "Số chiếc",
      currency: "Tiền tệ",
      subtotal: "Tiền hàng",
      discount: "Giảm giá",
      shippingCharged: "Phí ship người mua trả",
      tax: "Thuế",
      total: "Tổng tiền",
      margin: "Lãi",
      refund: "Cần trả lại người mua",
      refunded: "Đã trả lại người mua",
      refundStatus: "Hoàn tiền",
      requestId: "Mã yêu cầu",
      reference: "Mã đơn ở shop",
      shareKey: "Link cho người mua",
      paidWith: "Thanh toán qua",
      buyerMail: "Email link xem đơn",
      cancelMail: "Email báo huỷ",
    },
  },
  "pod.checkouts": {
    entity: "Lượt đặt ở shop",
    list: "Lượt đặt ở shop",
    fields: {
      storeId: "Store",
      title: "Sản phẩm",
      status: "Trạng thái",
      country: "Quốc gia",
      currency: "Tiền tệ",
      subtotal: "Tiền hàng",
      shipping: "Phí giao hàng",
      total: "Tổng tiền",
      paidWith: "Thanh toán qua",
      payment: "Mã thanh toán",
      orderId: "Đơn hàng",
      problem: "Vì sao chưa có đơn",
      origin: "Địa chỉ trong mail cho người mua",
    },
  },
  "pod.refunds": {
    entity: "Lần hoàn tiền",
    list: "Lần hoàn tiền",
    fields: {
      storeId: "Store",
      orderId: "Đơn hàng",
      amount: "Số tiền",
      currency: "Tiền tệ",
      paidOn: "Ngày trả",
      reference: "Mã giao dịch",
      status: "Trạng thái",
      takenBackReason: "Vì sao rút lại",
      buyerMail: "Email cho người mua",
    },
  },
  "pod.order_contacts": {
    entity: "Liên hệ người mua",
    fields: {
      orderId: "Đơn hàng",
      email: "Email",
      phone: "Điện thoại",
      addressLine1: "Địa chỉ",
      addressLine2: "Địa chỉ (dòng 2)",
      city: "Thành phố",
      region: "Bang / tỉnh",
      postalCode: "Mã bưu chính",
    },
  },
  "pod.order_lines": {
    entity: "Dòng hàng",
    fields: {
      position: "Thứ tự",
      title: "Sản phẩm",
      sku: "SKU",
      color: "Màu",
      size: "Size",
      quantity: "Số lượng",
      unitPrice: "Đơn giá",
      unitBaseCost: "Giá vốn",
      discount: "Giảm giá",
      again: "In lại",
    },
  },
  "pod.order_notes": {
    entity: "Ghi chú",
    fields: { orderId: "Đơn hàng", text: "Ghi chú" },
  },
  "pod.fulfillments": {
    entity: "Phần việc",
    list: "Phần việc",
    fields: {
      ...buyer,
      storeId: "Store",
      orderId: "Đơn hàng",
      partnerId: "Đối tác",
      title: "Sản phẩm",
      pieces: "Số chiếc",
      status: "Trạng thái",
      summary: "Vì sao chọn đối tác này",
      blockCode: "Mã vướng",
      blockReason: "Vì sao bị vướng",
      cancelReason: "Lý do huỷ",
      cancelledAt: "Ngày huỷ",
      assignee: "Người phụ trách",
      shipBy: "Hạn gửi hàng",
      resolveIssueBy: "Hạn xử lý sự cố",
      currency: "Tiền tệ",
      total: "Người mua trả",
      fulfillmentCost: "Chi phí sản xuất",
      shippingCost: "Chi phí vận chuyển",
      issueCost: "Chi phí sự cố của shop",
      issueRefund: "Tiền trả lại khách",
      margin: "Lãi",
      issueType: "Loại sự cố",
      issueStatus: "Tình trạng sự cố",
      issueResolution: "Cách xử lý",
      issueNotes: "Ghi chú sự cố",
      shipmentStatus: "Giao hàng",
      carrier: "Hãng vận chuyển",
      trackingNumber: "Mã vận đơn",
      trackingUrl: "Link theo dõi",
      shipmentNotes: "Ghi chú giao hàng",
      shippedAt: "Ngày gửi",
      deliveredAt: "Ngày giao",
      settlementStatus: "Đối soát",
      settlementNotes: "Ghi chú đối soát",
      buyerMail: "Email cho người mua",
      buyerSms: "SMS cho người mua",
      replaces: "Tiếp nối phần việc",
      replaceReason: "Vì sao có phần việc mới",
    },
    actions: {
      plan: "Phân công",
      reroute: "Chọn đối tác",
      printAgain: "In lại",
      changePartner: "Đổi đối tác",
      openIssue: "Báo sự cố",
      setIssueStatus: "Đổi tình trạng",
      handleIssue: "Ghi cách xử lý",
      ship: "Cập nhật giao hàng",
      settle: "Ghi chi phí",
      cancel: "Huỷ phần việc",
    },
  },
};

const en: Record<string, EntityLabelOverrides> = {
  // The form of a new order asks for these without a label of the server at hand.
  "pod.orders": {
    fields: {
      storeId: "Store",
      customerName: "Name",
      country: "Country",
      subtotal: "Subtotal",
      discount: "Discount",
      shippingCharged: "Shipping paid by the buyer",
      tax: "Tax",
    },
  },
  "pod.order_contacts": {
    fields: {
      email: "Email",
      phone: "Phone",
      addressLine1: "Address",
      addressLine2: "Address line 2",
      city: "City",
      region: "State or region",
      postalCode: "Postal code",
    },
  },
  "pod.fulfillments": {
    actions: {
      plan: "Assign",
      reroute: "Choose a partner",
      printAgain: "Print again",
      changePartner: "Another partner",
      openIssue: "Report an issue",
      setIssueStatus: "Change the status",
      handleIssue: "Record what is done",
      ship: "Update the shipment",
      settle: "Record the costs",
      cancel: "Cancel this part",
    },
  },
};

for (const [index, [locale, labels]] of Object.entries({ en, vi }).entries()) {
  const into = (entityLabelOverrides[locale] = { ...entityLabelOverrides[locale], ...labels });
  for (const [entity, fields] of Object.entries(values)) {
    into[entity] = {
      ...into[entity],
      values: Object.fromEntries(
        Object.entries(fields).map(([field, names]) => [
          field,
          Object.fromEntries(Object.entries(names).map(([value, name]) => [value, name[index]!])),
        ]),
      ),
    };
  }
}
