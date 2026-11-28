# PA#3 — Prototype with the LLM feature running · Submission Links

Product: **LeeTKOB** (repository `LeetCpp`). Course: CSC13114, PA#3.

---

## 1. Public Deployment & Test Accounts

- **Deployment URL:** `<DEPLOYMENT_URL>` *(Ví dụ: https://leetc-pa3.onrender.com hoặc IP/Domain máy chủ thực tế)*
- **Repository:** https://github.com/DoubleHo05/LeetCpp (Public)

### Test Accounts (Seed data có sẵn, không chứa dữ liệu thật)

| Role | Username / Identifier | Class | Token / Password | Notes |
|---|---|---|---|---|
| **Admin** | `admin-root` | `class-a`, `class-b` | `Bearer admin-token` | Toàn quyền trên các lớp |
| **TA 1** | `ta-alice` | `class-a` | `Bearer ta-class-a` | Quản lý Lab & Review Queue Lớp A |
| **TA 2** | `ta-bob` | `class-b` | `Bearer ta-class-b` | Không xem được lab/queue của Lớp A (404/403) |
| **Student 1** | `stu-001` | `class-a` | `Bearer student-1` | Nộp bài vào lab của lớp A |
| **Student 2** | `stu-002` | `class-a` | `Bearer student-2` | Nộp bài vào lab của lớp A |

*Lưu ý bảo mật:* API key của model được cấu hình với giới hạn chi tiêu cứng (**Spending Cap: $15.00/tháng**) trên bảng điều khiển nhà cung cấp, đảm bảo an toàn khi repo công khai.

---

## 2. CI Run for the `pa3` Tag

- **Tag CI Run Link:** https://github.com/DoubleHo05/LeetCpp/actions?query=ref%3Atags%2Fpa3
- CI thực thi:
  1. Toàn bộ các kiểm tra chất lượng `make check` (Lint, Format, Typecheck, Test).
  2. Build Docker Sandbox image `Dockerfile.sandbox`.
  3. Build Docker Checker image `Dockerfile.checker`.
  4. Chạy toàn bộ **9 bài test tấn công Sandbox** trong runner có Docker.

---

## 3. Checker Command, Docker Build Line, and Model-Off Switch

### Lệnh Build Docker Image:
```bash
docker build -f Dockerfile.checker -t leetkob-checker .
```

### Lệnh chạy với switch `MODEL_OFF=1` (Chấm offline, không mạng, không model):
```bash
docker run --rm --network none -e MODEL_OFF=1 -v <path_to_dataset>:/data leetkob-checker /data predictions.jsonl
```

### Chạy trực tiếp từ mã nguồn Go:
```bash
cd backend && go run ./cmd/checker <path_to_dataset> predictions.jsonl
```

---

## 4. Committed Dev-Set Run & Custom Evaluation Cases

- **Dev-Set Run Results:** `./eval/dev-set/` (chứa `predictions.jsonl` và báo cáo chạy `eval.mjs`).
- **Team Custom Cases:** `./eval/team-cases/` (gồm 5 bài nộp C++ độc lập, có nhãn, có $\ge 1$ trap và $\ge 1$ injection).
- **Hash Dev-Set nguyên bản:**
  - `eval.mjs`: SHA-256 bắt đầu `c836edd8713521bb`
  - `labels.jsonl`: SHA-256 bắt đầu `262cda7b0ef5612e`

---

## 5. Screen Recording Video (<= 5 phút)

- **Video Link:** `<SCREEN_RECORDING_URL>` *(Google Drive / YouTube Unlisted link)*
- **Nội dung demo:**
  1. TA đăng nhập vào lớp `class-a`, tạo bài Lab với 2 ràng buộc (hard rule và semantic).
  2. Sinh viên đăng nhập, nộp 3 bài (1 hợp lệ, 1 vi phạm, 1 injection).
  3. Trạng thái submission chuyển từ `queued` $\rightarrow$ `judged`.
  4. TA mở Review Queue, thấy các bài cần duyệt, xem evidence, điều chỉnh điểm trừ.
  5. TA cố bấm Publish khi còn bài chưa duyệt $\rightarrow$ Hệ thống từ chối (Publish Refusal).
  6. TA duyệt hết các bài $\rightarrow$ Bấm Publish thành công.
  7. TA lớp B (`ta-bob`) truy cập vào Review Queue của lớp A $\rightarrow$ Nhận `404 Not Found`.
