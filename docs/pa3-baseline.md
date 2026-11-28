# PA#3 Baseline Summary — LeeTKOB (`LeetCpp`)

Tóm tắt hiện trạng kỹ thuật kế thừa từ PA#2 theo yêu cầu `AGENT_PLAN.md` §0.

---

## 1. Convention & Never List (`AGENTS.md`)

- **Tech Stack cốt lõi:**
  - Frontend: Next.js (App Router), React, TypeScript, Tailwind CSS. Quản lý gói bằng `pnpm`.
  - Backend: Go (Go Modules, standard library `net/http`).
  - Database: PostgreSQL (local qua Docker Compose).
  - Lệnh chất lượng thống nhất: `make check` (gồm `lint`, `format-check`, `typecheck`, `test`).
- **Phân cấp quyền (Agent Permissions):**
  - *Tier 1 (Allowed):* Đọc code, sửa code, chạy kiểm tra cục bộ, viết tài liệu.
  - *Tier 2 (Ask first):* Thêm thư viện/dependency mới, sửa DB schema/migration, thay đổi CI/CD.
  - *Tier 3 (Never):* Đụng hệ thống production, lộ Docker socket cho sandbox, bypass giới hạn bảo mật, tự ý push/commit không phép.
- **Never List (Luật cấm tuyệt đối):**
  1. Không bao giờ lộ credentials, model API keys vào sandbox, repo, log hay client.
  2. Không gọi LLM API thật trong Unit tests (chỉ dùng fake/mock model).
  3. Không sửa test chỉ để cho code pass (chỉ sửa code, hoặc sửa contract trước).
  4. Không sửa eval data, dev set hay labels (`eval.mjs`, `labels.jsonl`, file `.cpp`).
  5. Không làm lỏng quy tắc bảo mật sandbox hay CI check.
  6. Không commit file `.env` hay secrets.
  7. Không đổi thứ tự ưu tiên lỗi (error-precedence) trong code mà không sửa contract và test.

---

## 2. Cấu hình CI (`.github/workflows/ci.yml`)

- **Trigger:** Mọi pull request vào `main`, push vào `main`, và push tag `pa2` (và sắp tới là `pa3`).
- **Required Status Check:** Job `checks` chạy trên `ubuntu-latest`.
- **Lệnh thực thi:** Chạy duy nhất `make check` (chạy lần lượt vet, gofmt, build, go test cho backend và lint, format:check, typecheck, vitest cho frontend).
- **Cơ chế chặn:** Nhánh `main` đã bật Branch Protection bắt buộc `checks` phải xanh mới cho merge.

---

## 3. Hợp đồng API & Phân quyền (`docs/contract/*.md`)

- **Endpoint hiện có:** `POST /labs/{labId}/submissions` (nộp mã nguồn C++).
- **Mã lỗi cho TA lớp khác / Người ngoài lớp:**
  - Role `ta` hoặc `admin` cố tình nộp bài $\rightarrow$ `403 role-not-allowed`.
  - Sinh viên không thuộc lớp sở hữu lab $\rightarrow$ `404 lab-not-found` (nhằm che giấu sự tồn tại của Lab trước người ngoài).
  - Đối với các endpoint quản lý của TA trong PA#3 (`GET /labs/{labId}/review-queue`, `POST /labs/{labId}/publish`): TA của lớp khác cố truy cập lab không thuộc quyền quản lý sẽ nhận `404 lab-not-found` (hoặc `403` tương ứng theo quy tắc ownership).

---

## 4. Stack hiện tại & Cách chạy

- **Backend:** Go 1.23+, cấu trúc `backend/cmd/api` và `backend/internal/api`.
- **Store:** `InMemoryStore` trong bộ nhớ (PA#2) phục vụ 21 contract tests.
- **Frontend:** Next.js tại `frontend/`.
- **Chạy kiểm tra toàn bộ:** `make check` (hoặc `go test ./...` trong `backend/`).

---

## 5. Hiện trạng từ `SELF_ASSESSMENT_REPORT.md` (Những gì PA#2 chưa làm)

PA#2 đạt 100/100 về mặt Harness & Quality Gate. Các thành phần được để lại cho PA#3 xây dựng gồm:
1. **Database & Queue thật:** Chưa có PostgreSQL schema hoàn chỉnh; chưa có bảng `jobs` và tiến trình `worker` riêng biệt.
2. **Docker Sandbox Runner:** Chưa có môi trường chạy code C++ cô lập với 9 tiêu chuẩn an toàn tối thiểu và 9 bài test attack.
3. **Hard Rules Engine:** Chưa có bộ phân tích AST C++ (tree-sitter/libclang) để bắt ban-list mà không dính bẫy (traps).
4. **LLM Feature & Guardrails:** Chưa có Model Client gọi LLM, chưa có Schema Validator, Timeout, Cost Cap, và Call Log.
5. **Review Queue & Publish Action:** Chưa có API và UI cho TA xem xét phán quyết và áp điểm trừ trước khi công bố.
6. **Checker CLI & Eval:** Chưa có tool dòng lệnh chấm điểm offline với switch `MODEL_OFF=1`.
