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
| RS3 | CI đỏ kéo dài, workflow đang bị tắt, không chạy `frontend-v2` | P1 | Sửa trực tiếp |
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

1. **Test, không ổn định.** Package fail thay đổi theo lần chạy:
   `pkg/pdsql` + `pkg/pdelasticsearch` ở lần cuối, `backoffice/migrations` +
   `pkg/pdelasticsearch` ở một lần khác. Lỗi là `connection reset by peer` và
   `EOF`. `pkg/testkit` chỉ chờ cổng mở (`wait.ForListeningPort`), chưa chờ
   dịch vụ trả lời; riêng `testkit.PostgresDB` có retry. Nguyên nhân khả dĩ
   nhất là test chạy trước khi container sẵn sàng. **Chưa tái hiện được**
   (không tải được image). Thử sửa: chờ bằng truy vấn SQL cho Postgres và
   bằng HTTP cho Elasticsearch.
2. **Lint, 74 lỗi.** 67 `lll`, 4 `testifylint`, 2 `unparam`,
   1 `staticcheck`. Nhiều `lll` nằm ở resolver do gqlgen sinh chữ ký hàm và ở
   câu SQL, nên cần chọn giữa exclude theo đường dẫn và xuống dòng.
3. **govulncheck, 15 lỗ hổng.** 13 có bản vá:
   - Go `1.26.5` → `1.26.6` (cả `go.mod` và `ci.yml`)
   - `google.golang.org/grpc` → `v1.83.1`
   - `golang.org/x/crypto` → `v0.56.0`
   - `github.com/moby/go-archive` → `v0.3.0`
   - `go.opentelemetry.io/otel` → `v1.41.0`
   - `go.mongodb.org/mongo-driver` → `v1.17.7`

   2 lỗi của `github.com/docker/docker` chưa có bản vá, nên job vẫn đỏ sau
   khi nâng bản. Cần chốt cách chấp nhận có ghi lý do.

Ngoài ra `ci.yml` không nhắc tới `frontend-v2`, chỉ build `frontend/` đã đóng
băng. Cần thêm job `format:check`, `build`, `test`. Khi máy không có Docker,
test phải skip nhưng lại fail, vì `isDockerUnavailable` không nhận ra lỗi
`rootless Docker not found`.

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

## Thứ tự làm

1. **CI xanh (RS3).** Làm trước để các bước sau có lưới an toàn. Sau khi merge
   phải bật lại workflow trong tab Actions.
2. **RS1 + RS2 + RS4** trong một PZEP: "vào workspace trên `frontend-v2`".
3. **QA (RS5).** Pass thì đạt điều kiện ra khỏi R5; cập nhật
   `STATUS_CURRENT.md` và `backbone-flow-refactor.md` (RS10).
4. **RS7, RS6, RS9, RS8.**
5. **Wave 7** (scale tenancy, viết PZEP trước), rồi tới R6.

Chưa nên làm lúc này: PZEP-0003 (tách IAM SDK) và mở rộng catalog, partner,
order, settlement. Các việc này không giúp backbone chạy được.

## Cần chủ dự án quyết định

- Lint `lll`: exclude resolver/SQL, hay sửa từng dòng? Đề xuất: exclude
  resolver, sửa phần còn lại.
- 2 lỗ hổng `docker/docker` chưa có bản vá: có chấp nhận tạm không?
- Đăng nhập Google: làm ngay hay ẩn nút? Đề xuất: ẩn nút tới khi backbone pass.

## Đã kiểm tra và chưa kiểm tra

- `frontend-v2` tại commit này: `format:check`, `build`, `test` đều pass.
- `go test` không có Docker: các fail đã thấy đều do test cần container.
- RS1, RS2, RS6, RS7, RS8 kết luận từ đọc code, chưa chạy trên trình duyệt.
- Chưa chạy: Docker dev stack, cluster K8s, test cần container.
