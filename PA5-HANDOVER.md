# Bàn giao PA05 cho nhóm

**Hạn nộp:** 22:00 ngày 23/12/2026 (giờ Việt Nam).

**Giữ bản chấm:** Duy trì deployment public chạy đúng commit gắn tag `pa5` từ ngày 24/12 đến 22:00 ngày 30/12/2026.

**Mốc code hiện tại:** `main` tại `47d8920`, đã merge PA04. Khi soạn bàn giao, các thay đổi PA05 còn ở working tree và chưa có tag `pa5`. Điểm tự chấm tạm thời là **22/100**.

## Phần nhóm có thể dùng ngay

| Hạng mục | Tài liệu và trạng thái |
| --- | --- |
| Hồ sơ nộp | [PA5.md](PA5.md) có hướng dẫn và các mục chờ kết quả. [Bảng tự chấm](SELF_ASSESSMENT_REPORT.md) ghi điểm dựa trên bằng chứng hiện có. |
| Post-mortem và AI log | [Post-mortem lỗi LayoutProps](docs/postmortem/2026-11-01-layoutprops-ci.md) có timeline và bằng chứng CI. [AI-LOG.md](AI-LOG.md) có mục #26–27 cho PA05. |
| Load test | [Runner](load/run.py), [Dockerfile](load/Dockerfile), [bài C++ mẫu](load/submission.cpp) và [mẫu kết quả](load/RESULT.md) đã sẵn sàng để chạy thử. API giả lập nhận đủ 80 lượt gửi đầu trong 0,094 giây và trả đủ 80 kết quả. Đã kiểm tra retry `429` giữ nguyên idempotency key. Còn chờ build image và chạy trên deployment public. |
| Tài khoản chấm | Có mẫu `ACCESS.md` trống ở máy đã chuẩn bị hồ sơ. [`.gitignore`](.gitignore) bỏ qua file này. Người deploy điền bản local và chuyển riêng cho người đóng zip. |

## Việc cần nhận và bàn giao lại

| Thứ tự | Người phụ trách | Việc cần làm | Bằng chứng trả lại |
| --- | --- | --- | --- |
| **1A · Làm ngay** | **Tính năng** | Dùng nền PA04. Thêm cập nhật judge tự động và phúc khảo theo [FAQ dẫn trong PA5.md](PA5.md#product-owner-faq). Kiểm thử chặn phúc khảo trước Publish và phúc khảo bài người khác. Kiểm thử bác có lý do và chấp nhận làm cập nhật điểm, giữ lịch sử ai quyết định, lúc nào, vì sao. FAQ giữ phúc khảo đã bác ở trạng thái đóng, nên dùng khoản trừ riêng để kiểm thử ca chấp nhận. | PR hoặc SHA, kết quả `make check`, bài test và các bước tái hiện. |
| **1B · Làm song song** | **Deploy** | Dựng URL HTTPS, PostgreSQL và worker có sandbox. Kiểm tra một bài đi hết API → queue → worker → verdict. Bổ sung endpoint phiên bản, chốt cấu hình từng môi trường và cách rollback. Chuẩn bị tài khoản Admin, TA, hai sinh viên cùng lớp và 80 tài khoản riêng cho lab tải. | URL public, endpoint version, SHA đang chạy, các bước deploy và rollback. Điền phần [deployment](PA5.md#public-deployment) và tạo `ACCESS.md` local. |
| **2 · Khi API và worker chạy** | **Deploy + tính năng** | Nối log theo submission ID và trace qua API, queue, worker, sandbox, hard rules, model đến verdict. Dựng dashboard, ghi SLO và thu bằng chứng alert đã kích hoạt. Cấp quyền xem. | Link dashboard/trace, submission ID và giờ của một lượt thử, timestamp alert khớp log hoặc thông báo, model đang dùng và chi phí đo của một lab. Điền [PA5.md](PA5.md#observability-slo-and-alert) và [AI-LOG.md](AI-LOG.md#pa05-operational-evidence-pending). |
| **3 · Khi có tài khoản test và telemetry** | **Deploy chạy, QA gom bằng chứng** | Làm theo [lệnh Docker](PA5.md#load-test), điền `.env.pa5-load` local. Chạy đủ 80 tài khoản vào cùng lab, giữ sandbox và cap bật. Đối chiếu danh sách submission ID với telemetry để đo model calls và USD. | Điền [load/RESULT.md](load/RESULT.md) với giờ, URL/SHA thực chạy, JSON, ảnh dashboard, số liệu server/model, điểm nghẽn đầu tiên và commit sửa nếu có. Mục tiêu rubric: gửi đủ trong 10 giây, 80/80 có kết quả trong 15 phút, không trùng, không 5xx. |
| **4 · Chốt bản nộp** | **Cả nhóm, QA đóng gói** | Chạy `make check` trước khi push. Người có quyền chốt và push tag `pa5`, xác minh version public khớp SHA. Sau khi tag, quay một video liên tục tối đa 10 phút trên URL public và điền link vào PA5.md. Chốt điểm theo bằng chứng và bảo đảm một thành viên nộp đúng hạn. | Tag trên origin, URL/SHA đối chiếu, link video, bản tự chấm cuối và 1 zip chứa repo, `.git` và `ACCESS.md`. |

## Cách chuyển giao

1. **Chuyển phần code và tài liệu qua Git.** Người có quyền tạo nhánh `codex/pa5-handover` từ working tree hiện tại, rà diff, rồi commit các file công khai trong danh sách bên dưới. Push nhánh và mở PR vào `main`. Gửi link PR cho nhóm. Nếu chưa thể push, gửi riêng một zip tạm với đúng danh sách file công khai, để đồng đội chép vào checkout tại `47d8920`. Zip tạm này khác zip nộp bài.
2. **Chuyển quyền truy cập qua kênh riêng.** Người deploy giữ `.env.pa5-load` ở máy chạy load test. Người đóng zip nhận `ACCESS.md` qua kênh riêng, đặt ở root checkout và kiểm tra `git check-ignore -v ACCESS.md` trước khi đóng gói. File này chứa tài khoản Admin, TA, hai sinh viên và quyền chỉ đọc cho logs, traces, dashboard/alert. Dùng tài khoản riêng cho chấm. Giữ thông tin đăng nhập ngoài PR, tin nhắn nhóm công khai và ảnh dashboard.
3. **Chốt đầu mối và nơi trả bằng chứng.** Khi nhận bàn giao, mỗi người xác nhận việc mình nhận và thời điểm dự kiến trả kết quả. Gửi lại link PR/SHA, URL phiên bản và link bằng chứng theo bảng trên. Người nộp cập nhật [bảng tự chấm](SELF_ASSESSMENT_REPORT.md), kiểm tra zip có `.git` và `ACCESS.md`, đặt tên `<StudentID1>-<StudentID2>-<StudentID3>_<total>.zip` với MSSV tăng dần và nộp bằng tài khoản trường của một thành viên.

### Danh sách file công khai để chuyển

- [.gitignore](.gitignore), [PA5-HANDOVER.md](PA5-HANDOVER.md), [PA5.md](PA5.md), [AI-LOG.md](AI-LOG.md) và [SELF_ASSESSMENT_REPORT.md](SELF_ASSESSMENT_REPORT.md)
- [Post-mortem LayoutProps](docs/postmortem/2026-11-01-layoutprops-ci.md)
- [Dockerfile](load/Dockerfile), [run.py](load/run.py), [submission.cpp](load/submission.cpp) và [RESULT.md](load/RESULT.md)

### Tin nhắn gửi nhóm

> Mình đã chuẩn bị hồ sơ PA05, post-mortem và load runner. Mọi người xem PA5-HANDOVER.md trong PR để nhận phần deploy hoặc tính năng. Mình phụ trách QA, hồ sơ và đóng gói. Bạn deploy gửi lại URL, version/SHA, link dashboard và kết quả load test. Mình nhận thông tin tài khoản chấm qua kênh riêng.
