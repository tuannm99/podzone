# Sprint 2: Backbone chạy trọn trên `frontend-v2`

Parent index: [04 Sprint Planning](./README.md).

Trạng thái: chủ dự án duyệt 2026-12-22. Giai đoạn 2 đã code xong trong PR #5;
giai đoạn 1 chờ bật lại workflow CI, giai đoạn 3 đã chạy với service thật, còn
chạy trên Docker dev.

## Mục tiêu

Một user mới đăng ký, tạo workspace, tạo store, chờ store sẵn sàng, mở
Backoffice và thấy dữ liệu thật trên `frontend-v2`, không sửa DB hay KV bằng
tay. Đây là điều kiện ra khỏi R5 trong
[Recovery plan](../06-recovery/recovery-plan.md).

SRS: AUTH-001, IAM-001, ONB-001, ONB-002, ONB-003, BO-001. Bằng chứng và mã RS:
[Recovery status](../07-problems/recovery-status-2026-12-22.md).

## Tổng quan

| Giai đoạn | Nội dung | Điều kiện để sang bước sau |
|---|---|---|
| 1 | CI xanh | PR #5 pass hết và được merge |
| 2 | Code PZEP-0021 | PZEP được duyệt, 5 task merge |
| 3 | QA trên Docker dev | 6 kịch bản pass |
| 4 | Dọn các việc còn lại | RS6, RS8, RS9 xong |
| 5 | Wave 7: scale tenancy | PZEP riêng được duyệt |
| 6 | Mở rộng sản phẩm (R6) | Làm từng lát cắt |

Giai đoạn 1 đến 3 thuộc sprint này. Giai đoạn 4 đến 6 là hướng đi tiếp, mỗi
phần sẽ có task riêng.

## Giai đoạn 1: CI xanh (RS3)

1. Chủ dự án bật lại workflow `CI` và `CodeQL` trong tab Actions.
2. Chạy CI trên PR #5, sửa đến khi pass. Chú ý `pkg/pdmongo` và
   `pkg/pdelasticsearch`, vì chưa chạy được ở máy phát triển.
3. Chạy lại job test vài lần: lỗi cũ lúc có lúc không, một lần pass chưa đủ.
4. Merge. Nên bật branch protection bắt buộc CI pass.

## Giai đoạn 2: PZEP-0021 (RS1, RS2, RS4, RS7)

Chi tiết: [PZEP-0021](../09-pzep/PZEP-0021-frontend-v2-workspace-entry.md).

| Task | Việc | Phụ thuộc |
|---|---|---|
| 0001 | Backoffice từ chối khi `X-Tenant-ID` lệch token | Không |
| 0002 | Test cho interceptor, guard, trạng thái store hiện có | Không |
| 0003 | `tenantGuard`, tenant theo URL, xử lý lệch tenant | 0001, 0002 |
| 0004 | Form tạo workspace đầu tiên | 0003 |
| 0005 | Sửa nút Retry, ẩn nút Google | Không |

## Giai đoạn 3: QA trên Docker dev (RS5)

Chạy `make docker-dev`, mở `http://localhost:3004`, lưu ảnh chụp và kết quả.

| # | Kịch bản | Kết quả mong đợi |
|---|---|---|
| 1 | User mới: đăng ký → workspace → store → Backoffice | Thấy số sản phẩm của store |
| 2 | Hai workspace, hai tab; mở link của workspace kia | Không bao giờ thấy dữ liệu nhầm workspace |
| 3 | Store ở `pending`, `provisioning`, `blocked`, `failed` | Đúng nhãn, không có nút Open |
| 4 | Thành viên không phải owner, có và không có quyền vào store | Vào được, hoặc báo rõ quyền còn thiếu |
| 5 | `auto_approve: false`, admin duyệt ở `/admin/onboarding` | Duyệt chạy; user thường bị chặn |
| 6 | Token hết hạn khi đang dùng; refresh token hết hạn | Tự làm mới; về trang đăng nhập |

Kịch bản 3 cần một script seed cho dev để đưa request vào từng trạng thái.
Kịch bản 2 cần user có hai workspace, tạo bằng seed hoặc platform admin.

**Kết quả 2026-12-22:** cả 6 kịch bản đạt với service thật nhưng không qua Docker;
môi trường, các lỗi đã sửa và phần còn lại ở
[Recovery status](../07-problems/recovery-status-2026-12-22.md).

**Kết quả 2026-12-23:** cả 6 kịch bản đạt trên stack Docker dev, xem
[phần Docker dev](../07-problems/recovery-status-2026-12-22.md#chạy-trên-docker-dev-2026-12-23).

Lỗi tìm được: ghi vào `docs/07-problems`, sửa thành task riêng, rồi chạy lại
kịch bản đó. Khi cả 6 pass, cập nhật `STATUS_CURRENT.md`,
`backbone-flow-refactor.md` và traceability matrix, đánh dấu R5 xong.

## Giai đoạn 4: Dọn việc còn lại

1. **RS9:** bật `tenant_role_enabled` (PZEP-0015) trên Docker dev, chạy lại kịch
   bản 1, 2 và 4. Có lỗi thì tắt cờ để quay lại.
2. **RS8:** URL API cho production. Cần chốt cách deploy trước: cùng domain hay
   cấu hình lúc chạy.
3. **RS6:** đã code theo
   [PZEP-0022](../09-pzep/PZEP-0022-google-sign-in-on-frontend-v2.md), còn thử với
   Google OAuth client thật. RS13 (người được thêm bằng email) đã sửa cho
   Google. Xác minh email và đặt mật khẩu qua email đã code theo
   [PZEP-0023](../09-pzep/PZEP-0023-email-verification-and-password-setup.md), còn
   thử trên Docker dev.
4. Đưa kịch bản 1 thành test Playwright tự động. Là dependency mới nên cần
   quyết định riêng.

## Giai đoạn 5: Wave 7, scale tenancy

Thứ tự theo
[platform-scaling](../07-problems/platform-scaling-2026-07-23.md), chia làm ba
PZEP:

1. **Kết nối và PgBouncer:** PS7 → PS6.
2. **Chọn cluster theo tải thật:** PS2 → PS1/PS3 → PS12.
3. **Database riêng và di chuyển tenant:** PS4, PS5. Lớn nhất và cần kế hoạch
   migration. PS5 phải có trước khi nhận khách thật.

## Giai đoạn 6: Mở rộng sản phẩm

Đề xuất đi theo dòng nghiệp vụ, mỗi bước là một lát cắt FE + BE có PZEP:

1. Product setup (SRS-CAT-001)
2. Partner (SRS-PARTNER-001)
3. Order và routing (SRS-ORDER-001); màn danh sách đã có
4. Fulfillment và settlement (SRS-SETTLEMENT-001)

Trước mỗi bước phải bổ sung acceptance criteria và contract đang `TBD` trong
traceability matrix.

## Rủi ro

| Rủi ro | Cách xử lý |
|---|---|
| Test vẫn lúc pass lúc fail sau PR #5 | Ghi lại cổng của các container khi fail, rồi sửa tiếp. Không tắt test |
| Backoffice kiểm tra tenant làm hỏng caller khác | Chỉ từ chối khi header có và khác token |
| Phân quyền store sau PZEP-0018 chưa chạy với policy thật | Kịch bản 4, làm sớm trong giai đoạn 3 |
| QA lộ thêm lỗi backbone | Sửa trước, chưa sang giai đoạn 4 |

## Ngoài phạm vi sprint

PZEP-0003 (IAM SDK), service mới, và mọi thay đổi trong `frontend/`.
