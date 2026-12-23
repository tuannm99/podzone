# Đánh giá tiến độ và việc cần làm, 2026-12-22

Parent index: [07 Problems And Recovery Evidence](./README.md).

Đánh giá tại commit `934ced6` (2026-08-03, commit cuối trên `master`). Đây là
bằng chứng và thứ tự ưu tiên, **không phải task spec**: việc nào ghi "cần
PZEP" thì phải có PZEP được duyệt trước khi code.

## Kết luận

Backbone **chưa chạy trọn trên `frontend-v2` cho user mới**: đăng ký xong là
kẹt, vì không có chỗ tạo workspace (RS1). Đường đi của user đã có workspace
thì đủ code, nhưng chưa ai click thử với backend thật. Làm RS1 đến RS5 trước,
rồi mới tới Wave 7 hay tính năng mới.

## Tổng hợp

| ID | Vấn đề | Mức | Loại việc |
|---|---|---|---|
| RS1 | User mới không tạo được workspace trên `frontend-v2` | P0 | FE, cần PZEP ngắn |
| RS2 | URL tenant và tenant trong JWT có thể lệch nhau | P1 | FE, cần PZEP (gộp với RS1) |
| RS3 | CI đỏ kéo dài, workflow đang bị tắt, không chạy `frontend-v2` | P1 | Đã sửa trên branch, chờ CI xác nhận |
| RS4 | `frontend-v2` chỉ có 1 test | P1 | Đi kèm RS1/RS2 |
| RS5 | Chưa có QA end-to-end trên trình duyệt | P1 | Kiểm chứng |
| RS6 | Đăng nhập Google không quay về được `frontend-v2` | P2 | FE + config, cần PZEP |
| RS7 | Nút Retry sai với hai trạng thái store | P2 | Sửa nhỏ, chốt hành vi trước |
| RS8 | Build production trỏ API về `localhost` | P2 | Chặn deploy, không chặn dev |
| RS9 | Role DB theo tenant (PZEP-0015) chưa bật | P2 | Rollout |
| RS10 | Docs trạng thái đã cũ | P3 | Docs |

## Chi tiết

### RS1: User mới bị kẹt sau khi đăng ký

- Đăng ký chỉ tạo root *organization* (`ensureRootOrganization`,
  `internal/auth/domain/auth_credentials.go`), không tạo tenant/workspace.
- Màn `/` chỉ liệt kê membership. Khi rỗng thì hiện "You don't belong to any
  workspace yet." và không có nút nào
  (`workspace-chooser.component.html`). Trong `frontend-v2/src` không có lời
  gọi tạo tenant nào.
- Backend đã sẵn sàng: `POST /auth/v1/iam/tenants` cho user chưa có
  membership tự tạo workspace đầu tiên
  (`internal/iam/controller/grpchandler/tenant_methods.go`).
- App cũ có form này: `frontend/apps/onboarding/src/pages/admin-home/`
  (`WorkspaceSetup.tsx`, `createTenantFromForm`). Khi port sang bị sót.

Xong khi: user vừa đăng ký tạo được workspace, chuyển được sang workspace đó
và vào màn stores; lỗi từ API hiện ngay trên màn hình. Không đổi API.

### RS2: Tenant trên URL lệch tenant trong JWT

- `ensureActiveTenant` chỉ được gọi khi bấm chọn workspace. `authGuard` chỉ
  kiểm tra đã đăng nhập, nên mở bookmark `/t/A/...` khi token đang ở tenant B
  thì không có bước chuyển. Hai tab ở hai workspace cũng gặp, vì token nằm
  chung trong `localStorage`.
- Backoffice lấy tenant từ JWT và bỏ qua `X-Tenant-ID`
  (`internal/backoffice/tenant_middleware.go`). Vì vậy
  `/t/A/backoffice/stores` có thể hiện danh sách store của **B**. Onboarding
  thì trả 403 khi lệch (`httphandler/authentication.go`).
- Đây không phải lỗ hổng phân quyền: user vẫn chỉ thấy tenant mình có quyền.
  Rủi ro là nhìn nhầm và sửa nhầm dữ liệu.

Hướng đề xuất: một guard cho `t/:tenantId` gọi `ensureActiveTenant` trước khi
vào route. Cân nhắc cho backoffice từ chối khi header lệch JWT, giống
onboarding; phần này đổi hành vi API nên phải ghi vào contract.

### RS3: CI

Trong 100 lần chạy gần nhất, các lần chạy theo lịch đều fail. GitHub đã tắt
workflow `CI` và `CodeQL` (`disabled_inactivity`). Lần chạy cuối là
2026-10-03, có 3 job fail:

1. **Test, không ổn định.** Package fail thay đổi theo lần chạy, lỗi là
   `connection reset by peer` và `EOF` khi nối tới `[::1]`.
2. **Lint, 74 lỗi**, trong đó 67 là `lll`.
3. **govulncheck, 15 lỗ hổng**, trong đó 2 của `docker/docker` không có bản vá.

Ngoài ra `ci.yml` không chạy `frontend-v2`.

**Đã sửa trên branch (2026-12-22), chờ xác nhận bằng một lần chạy CI thật:**

- Test: `pkg/testkit` chỉ publish và kết nối container qua IPv4. Nguyên nhân
  khả dĩ nhất: Docker có thể cấp cổng ngẫu nhiên khác nhau cho IPv4 và IPv6,
  còn `localhost` được thử `::1` trước, nên khi nhiều package chạy song song
  thì có thể nối nhầm container. **Chưa tái hiện được** (máy kiểm tra không có
  IPv6). Giả thuyết ban đầu, container chưa sẵn sàng, không tái hiện được khi
  thử với code cũ. Postgres giờ chờ tới khi chạy được một câu truy vấn. Máy
  không có Docker thì test skip thay vì fail.
- Lint: 0 lỗi. `lll` chỉ được bỏ qua cho `*.resolvers.go` do gqlgen ghi lại.
- govulncheck: 0 lỗ hổng ảnh hưởng tới code. Go lên `1.26.12`, nâng các
  dependency liên quan. Testcontainers bản mới không còn dùng `docker/docker`,
  nên không cần ngoại lệ nào.
- CI: thêm job `FE v2 — format, build, test` và nút chạy tay
  (`workflow_dispatch`); phiên bản Go lấy từ `go.mod`.

Còn lại: bật lại workflow `CI` và `CodeQL` trong tab Actions.

### RS4: Test cho `frontend-v2`

Test duy nhất là "should create the app". Ưu tiên phủ: `auth.interceptor`
(refresh rồi thử lại), `authGuard`, `platformAdminGuard`, `isReadyToOpen` và
guard mới của RS2.

### RS5: QA end-to-end

Lần kiểm chứng gần nhất là 2026-07-12, ở mức API và trên trạng thái `ready`
([backbone-flow-refactor](../06-recovery/backbone-flow-refactor.md)). Sau đó
đã đổi phân quyền store (PZEP-0018) và role DB (PZEP-0009). Kịch bản cần chạy:

1. Đăng ký user mới → tạo workspace → tạo store → chờ `ready` → mở Backoffice
   → thấy số liệu `productSetupSnapshot`. Không sửa DB/KV bằng tay.
2. Store ở `pending`, `provisioning`, `blocked`, `failed`: không có nút Open.
3. Thành viên tenant không phải owner được cấp quyền vào store (PZEP-0018).
4. Platform admin duyệt request ở `/admin/onboarding`; user thường bị chặn
   (PZEP-0020). Cần `auto_approve: false`, vì Docker dev đang để `true`.

### RS6: Đăng nhập Google

`frontend-v2` có nút Google nhưng không có route `/auth/google/callback`.
`APP_REDIRECT_URL` trong Docker dev mặc định là `http://localhost:3000/...`,
còn `frontend-v2` chạy ở cổng 3004. Nếu chưa làm thì nên ẩn nút.

### RS7: Nút Retry

- `failed_non_retryable` có nút Retry, nhưng backend không cho chuyển từ
  trạng thái này sang `queued`, nên bấm luôn lỗi.
- `pending_platform_setup` được backend cho retry nhưng không có nút.

### RS8: Environment production

`frontend-v2/src/environments/environment.ts` (`production: true`) dùng
`http://localhost:8080`, `:8800`, `:9080`.

### RS9: PZEP-0015

Code xong, `tenant_role_enabled` chưa bật ở môi trường nào. Bật trên Docker
dev sau khi RS5 pass, để lỗi nếu có không bị lẫn nguyên nhân.

### RS10: Docs

`STATUS_CURRENT.md` dừng ở 2026-07-11 và còn ghi R0/R1.

### RS11: Trang admin không hiện lỗi tải dữ liệu (P2, đã sửa)

Trong Angular 22, `resource.value()` throw khi request lỗi, nên template
`value()?.items ?? []` hỏng trước khi kịp hiện thông báo. Trang mới phải kiểm
tra `hasValue()` trước.

### RS12: Trang chọn store khi tab khác đổi workspace (P3, đã sửa)

Trang tự chuyển phiên về workspace của mình trước mỗi lần gọi onboarding. Tab
chạy nền ngừng tự làm mới để không giành phiên của tab đang dùng.

## Cập nhật sau PZEP-0021

RS1, RS2, RS4, RS7, RS11, RS12 đã sửa trong PR #5. Đã chạy trên trình duyệt với
API giả lập, chưa chạy với backend thật.

RS6 đã làm theo
[PZEP-0022](../09-pzep/PZEP-0022-google-sign-in-on-frontend-v2.md): chạy đủ luồng
trên trình duyệt với code auth và gateway thật, Postgres, Redis, nhưng Google và
IAM giả lập. Chưa thử với Google OAuth client thật.

### RS13: Người được thêm vào workspace bằng email không đăng nhập được (P2, đã sửa)

Thêm thành viên bằng email chưa có tài khoản sẽ tạo user không mật khẩu, không
username. Người đó không đăng ký được (email đã tồn tại), không đăng nhập bằng
mật khẩu được, và Google trả `account_exists`. Ngoài ra chỉ tạo được một user như
vậy, vì username rỗng phải là duy nhất.

Đã sửa: tài khoản mời có username riêng (`invited_<uuid>`), và người có email đó
nhận tài khoản khi đăng nhập Google lần đầu. Người không dùng Google nhận
email có link để chọn username và mật khẩu, theo
[PZEP-0023](../09-pzep/PZEP-0023-email-verification-and-password-setup.md). Còn
thử trên Docker dev.

## Chạy thử với service thật (2026-12-22)

Chạy 8 service Go cùng cấu hình Docker dev, với Postgres 16, PgBouncer, Redis,
MongoDB 9.0, Kafka 4.1.2, và `frontend-v2` bản build trên Chromium. Không có Docker, CDC, `catalog`
và APISIX (thay bằng một proxy chuyển tiếp). Cả 6 kịch bản của
[Sprint 2](../04-sprints/sprint-02-backbone-on-frontend-v2.md) đạt sau khi sửa các
lỗi dưới đây. User mới đi từ đăng ký tới Backoffice không cần sửa DB hay KV; store
sẵn sàng sau khoảng 10 giây.

| ID | Vấn đề | Mức | Trạng thái |
|---|---|---|---|
| RS14 | Platform admin không xem và không duyệt được yêu cầu store: migration 0024 và 0030 không thêm quyền vào policy | P1 | Đã sửa, migration IAM 0031 |
| RS15 | Token hết hạn trong Backoffice báo lỗi thay vì tự làm mới, vì lỗi GraphQL trả HTTP 200 | P1 | Đã sửa |
| RS16 | Chuyển sang workspace mình không thuộc về trả 500 | P3 | Đã sửa, trả 403 |
| RS17 | Bảng nhiều cột tràn khỏi khung, che nút thao tác | P3 | Đã sửa, bảng cuộn ngang |
| RS18 | Admin không từ chối được yêu cầu: chỉ `pending_approval` từ chối được, nhưng không có gì đưa store tới trạng thái đó | P2 | Đã sửa, từ chối được cả `requested` |
| RS19 | Thành viên mở được store nhưng danh sách Stores trong Backoffice rỗng, vì vẫn lọc theo `owner_id` | P2 | Đã sửa theo [PZEP-0024](../09-pzep/PZEP-0024-workspace-members-and-store-list.md) |
| RS20 | Gateway bỏ qua bộ lọc của mọi danh sách REST mà không báo lỗi | P2 | Đã sửa |
| RS21 | Partner trả thiếu loại sản phẩm, vùng, SLA, ưu tiên và chi phí qua gRPC, nên Backoffice chọn đối tác mà không biết các thông tin đó | P1 | Đã sửa cùng [PZEP-0025](../09-pzep/PZEP-0025-product-and-order-model.md) |

## Chạy trên Docker dev (2026-12-23)

Từ một bản clone mới, chạy đúng các file compose của `make docker-dev` với profile
`full`, rồi chạy cả 6 kịch bản Sprint 2, màn hình thành viên, sản phẩm, đơn hàng, mockup
và xử lý đơn trên Chromium. Tất cả đạt, có APISIX, CDC và `catalog`. Kịch bản 3 và 5
chạy với `auto_approve: false`.

Trước khi sửa, stack không lên được từ bản clone mới:

| ID | Vấn đề | Mức | Trạng thái |
|---|---|---|---|
| RS22 | Lệnh build chỉ lấy `cmd/<service>/main.go`, nên gateway không build được từ khi gói đó có thêm file. `Dockerfile` production và `Makefile` cũng vậy | P1 | Đã sửa, build cả gói |
| RS23 | Service Go thoát ngay vì `air` không tạo được `tmp/air-<service>` khi chưa có `tmp` | P1 | Đã sửa |
| RS24 | Lần build đầu bị hết bộ nhớ: service Go ở 512 MB, `frontend-v2` ở 768 MB | P1 | Đã sửa, 1 GB và 2 GB |
| RS25 | `dev-bootstrap` bỏ cuộc sau 90 giây, khi Backoffice còn đang build lần đầu | P2 | Đã sửa, chờ tối đa 10 phút |

Khác với máy thật: image Go dựng trên Debian vì kho gói Alpine bị chặn, và etcd lấy từ
`gcr.io`. Bản thân `Dockerfile.go-dev` và `Dockerfile` production vì thế chưa build thử.
Elasticsearch và Kibana (profile `search`) chưa chạy.

## Thứ tự làm

Plan chi tiết: [Sprint 2](../04-sprints/sprint-02-backbone-on-frontend-v2.md).

1. **CI xanh (RS3).** Làm trước để các bước sau có lưới an toàn. Sau khi merge
   phải bật lại workflow trong tab Actions.
2. **RS1 + RS2 + RS4** trong một PZEP: "vào workspace trên `frontend-v2`".
3. **QA (RS5).** Pass thì đạt điều kiện ra khỏi R5; cập nhật
   `STATUS_CURRENT.md` và `backbone-flow-refactor.md` (RS10).
4. **RS7, RS6, RS9, RS8.**
5. **Wave 7** (scale tenancy, viết PZEP trước), rồi tới R6.

Chưa nên làm lúc này: PZEP-0003 (tách IAM SDK) và mở rộng catalog, partner,
order, settlement. Các việc này không giúp backbone chạy được.

## Quyết định của chủ dự án (2026-12-22)

- Lint `lll`: bỏ qua cho resolver, sửa phần còn lại.
- Lỗ hổng `docker/docker`: được chấp nhận tạm, nhưng không còn cần thiết (xem RS3).
- Đăng nhập Google: ban đầu ẩn nút; sau đó duyệt PZEP-0022 và bật lại.
- Email Google trùng tài khoản có sẵn: từ chối, không tự gộp.

## Đã kiểm tra và chưa kiểm tra

- `frontend-v2` tại commit này: `format:check`, `build`, `test` đều pass.
- `go test` không có Docker: các fail đã thấy đều do test cần container.
- RS1, RS2, RS6, RS7, RS8 kết luận từ đọc code, chưa chạy trên trình duyệt.
- Sau khi sửa RS3: test cần Postgres và Redis pass với image dựng cục bộ
  (Postgres 16, không phải image `postgres:15` chính thức).
- Chưa chạy: cluster K8s, test cần Elasticsearch.
