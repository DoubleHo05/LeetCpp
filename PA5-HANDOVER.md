# PA05 — bàn giao để làm tiếp

Đọc file này trước khi tiếp tục trên `feat/pa5-handover`. Tài liệu chi tiết nằm ở [PA5.md](PA5.md), [hợp đồng API appeals](docs/contract/pa5-appeals.md), [kết quả kiểm tra local](docs/evidence/pa5-local-checks.md) và [bảng tự chấm](SELF_ASSESSMENT_REPORT.md).

**Hạn nộp:** 22:00 ngày 23/12/2026 (giờ Việt Nam).

**Giữ bản chấm:** Duy trì deployment public chạy đúng commit gắn tag `pa5` từ ngày 24/12 đến 22:00 ngày 30/12/2026.

**Mốc nền:** `main` tại `47d8920`, đã merge PA04. Các thay đổi PA05 nằm trên nhánh `feat/pa5-handover`; đối chiếu commit và trạng thái push bằng Git trước khi triển khai. **Chưa tạo tag `pa5`** và chưa có bằng chứng bản PA05 đang chạy public. Điểm tự chấm thận trọng là **22/100**, không phải điểm chính thức và chưa phản ánh tính năng đã triển khai.

## Đã làm cho PA05

| Phần | Trạng thái cụ thể |
| --- | --- |
| Chi tiết điểm trừ sau Publish | `GET /submissions/{id}` trả tổng trừ, điểm và từng khoản trừ gồm ràng buộc, số điểm, dòng bằng chứng, lý do và verdict ID. Trước Publish không trả dữ liệu chấm của TA; sinh viên khác không xem được bài. Chỉ bài nộp cuối trước hạn được tính và đưa vào review queue. Xem [store](backend/internal/api/store.go), [PostgreSQL](backend/internal/api/postgres.go) và [UI](frontend/app/page.tsx). |
| Giao diện realtime | Trang sinh viên lấy lại trạng thái bài nộp mỗi 2 giây khi đang mở bài; hiển thị chi tiết điểm trừ và appeals. TA có giao diện xem và quyết định appeal. |
| Appeals | Sinh viên gửi giải trình cho từng khoản trừ trong 7 ngày sau Publish; một appeal cho mỗi khoản. TA của lớp chấp nhận hoặc bác với lý do. Chấp nhận bỏ khoản trừ và cập nhật điểm, bác giữ appeal đóng. Có kiểm tra quyền, hợp đồng HTTP, lưu PostgreSQL và audit. Xem [API](backend/internal/api/appeals.go), [PostgreSQL](backend/internal/api/postgres_appeals.go), [migration](backend/migrations/005_appeals.sql). |
| Hỗ trợ vận hành | API có `GET /version` để đối chiếu SHA. Có cấu hình 80 token sinh viên thử tải qua biến môi trường của API. [Runner](load/run.py), [Dockerfile](load/Dockerfile), [bài mẫu](load/submission.cpp) và [mẫu báo cáo](load/RESULT.md) đã có. |
| Hồ sơ | [PA5.md](PA5.md), [AI-LOG.md](AI-LOG.md), [postmortem](docs/postmortem/2026-11-01-layoutprops-ci.md), hợp đồng appeals và mẫu bằng chứng đã được soạn. Postmortem có 7 mục, timeline và link CI trước/sau khi sửa. |

**Đã kiểm tra local:** `make check` và `TestPostgresHumanGate` trên PostgreSQL local thành công; xem [output đã ghi](docs/evidence/pa5-local-checks.md). Frontend có sáu test qua hai file, gồm polling, chi tiết khoản trừ, appeal bị bác/chấp nhận, đổi tài khoản khi polling còn chờ và quyết định TA. Docker image load đã build thành công ở local. Lần thử load 80/80 là trên API giả lập, **không phải** lần chạy public với model thật.

## Làm tiếp theo thứ tự

1. **Chốt chức năng trước.** Publish đã được sửa ở cả hai store để từ chối trước hạn nộp theo FAQ-12. Review đã được đổi sang quyết định `pass`/`violation`, lấy khoản trừ từ constraint theo FAQ-11; `unsure` sang `violation` đòi dòng bằng chứng khớp code theo FAQ-09. Quy tắc chỉ tính bài cuối trước hạn đã được áp dụng cho hàng đợi, điểm và appeal ở cả hai store. Test tích hợp PostgreSQL, test giao diện và `make check` đã qua với PostgreSQL local; xem [bằng chứng](docs/evidence/pa5-local-checks.md). Cần kiểm tra hành vi tương ứng trên bản public gắn tag và cập nhật hợp đồng theo mọi thay đổi tiếp theo.
2. **Làm khả năng quan sát và chuẩn bị thử tải.** Log local đã có `submission_id` qua API, queue, worker, sandbox test, hard rules, model và bước lưu verdict. [Runbook](docs/observability/pa5-runbook.md) đã có truy vấn dashboard, SLO đề xuất và ngưỡng alert; chưa có dashboard, trace hay alert chạy trên public. Render và Vercel hiện yêu cầu đăng nhập để kiểm tra deployment. Cần xác minh khả năng tìm log trên deployment và tạo trace thực qua các bước đó. Docker image của load runner đã build thành công local. Chuẩn bị 80 tài khoản riêng, lab mở có bài C++ mẫu và ràng buộc gọi model. File `env.pa5-load` người dùng gửi hiện là mẫu trống.
3. **Rà và chốt mã nguồn.** Xem diff của cả file tracked lẫn untracked; đừng bỏ quên migration, tests và docs. Chạy lại `make check` trước khi push. Đối chiếu SHA trên remote sau khi push. Cập nhật các câu cũ trong [PA5.md](PA5.md) và [bảng tự chấm](SELF_ASSESSMENT_REPORT.md) khi đã có bằng chứng mới.
4. **Khi sẵn sàng mới triển khai và lấy bằng chứng.** Người dùng xác nhận Vercel đã nối với repo `DoubleHo05/LeetCpp`, nhưng chưa rõ nhánh production. Kiểm tra Branch Tracking của môi trường Production và nhánh/SHA của deployment mới nhất; push `feat/pa5-handover` có thể chỉ tạo preview. Người triển khai đối chiếu SHA của frontend, API, worker với tag `pa5`; ghi URL HTTPS, `/version`, cách deploy/rollback, tài khoản chấm trong `ACCESS.md` local. Quay walkthrough sáu bước trên public URL; thu log, trace, dashboard và alert đã kích hoạt. Chạy 80 submission thật trong 10 giây, theo dõi đủ 80 kết quả trong 15 phút, không trùng/5xx, ghi model calls, USD, ảnh dashboard và điểm nghẽn vào [load/RESULT.md](load/RESULT.md). Sau đó chốt điểm tự chấm và đóng gói.

**Điểm số hiện tại:** [SELF_ASSESSMENT_REPORT.md](SELF_ASSESSMENT_REPORT.md) ghi 0/10 deploy, 0/20 chức năng public, 0/20 observability, 0/20 load thật, 17/20 postmortem, 5/10 AI log. `make check` qua là bằng chứng chất lượng local, chưa thay được các bằng chứng public mà rubric yêu cầu.

## Tệp cần mang theo khi tiếp tục

- Mã PA05: `backend/cmd/api/main.go`, `backend/internal/api/{store,postgres,review_queue,appeals,postgres_appeals}.go`, `backend/migrations/005_appeals.sql`, `frontend/app/page.tsx`.
- Kiểm tra: `backend/internal/api/appeals_test.go`, `backend/internal/api/postgres_human_gate_test.go`, [bằng chứng local](docs/evidence/pa5-local-checks.md).
- Hồ sơ: [PA5.md](PA5.md), [AI-LOG.md](AI-LOG.md), [SELF_ASSESSMENT_REPORT.md](SELF_ASSESSMENT_REPORT.md), [postmortem](docs/postmortem/2026-11-01-layoutprops-ci.md), [hợp đồng appeals](docs/contract/pa5-appeals.md), [báo cáo tải](load/RESULT.md).

Giữ `.env`, `.env.pa5-load`, token và `ACCESS.md` ngoài Git. `ACCESS.md` chỉ đưa vào zip nộp qua kênh riêng, với tài khoản chấm và quyền đọc dashboard. Trước khi đóng gói, đối chiếu toàn bộ hồ sơ với rubric và bằng chứng thật; không điền số liệu giả vào các mục còn chờ.
