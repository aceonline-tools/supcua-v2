# Vietnamese terminology change

Owner decision: 2026-11-30. Base: `1ee3284a619efb1dcd6107ea1da876426aff1451`.

35 Vietnamese catalogue entries changed; English and ids are unchanged. `{script}` remains a parameter name, not visible terminology. No non-catalogue Vietnamese native literals or former no-kịch-bản checks were found.

| id | Old vi | New vi |
|---|---|---|
| editor.conflictBody | Hotkey “{hotkey}” trùng với hotkey {field} của script “{name}”. | Hotkey “{hotkey}” trùng với hotkey {field} của kịch bản “{name}”. |
| editor.editScript | Sửa script | Sửa kịch bản |
| editor.newScript | Script mới | Kịch bản mới |
| editor.saveBadRequest | Cài đặt script chứa giá trị không được hỗ trợ. Hãy kiểm tra hotkey và các thao tác, rồi thử lại. | Cài đặt kịch bản chứa giá trị không được hỗ trợ. Hãy kiểm tra hotkey và các thao tác, rồi thử lại. |
| editor.saveFileFailed | Không thể ghi tệp script. Hãy kiểm tra dung lượng đĩa trống và quyền truy cập thư mục, rồi thử lại. | Không thể ghi tệp kịch bản. Kiểm tra dung lượng đĩa trống và quyền ghi thư mục, rồi thử lại. |
| editor.saveHotkeyConflict | {label} {hotkey} đã được script “{name}” sử dụng. Hãy chọn hotkey khác hoặc thay thế hotkey đó. | {label} {hotkey} đã được kịch bản “{name}” sử dụng. Hãy chọn hotkey khác hoặc thay thế hotkey đó. |
| editor.saveInternal | Không thể lưu script vì ứng dụng gặp lỗi. Hãy tiếp tục sửa và thử lại. | Không thể lưu kịch bản vì ứng dụng gặp lỗi. Hãy tiếp tục sửa và thử lại. |
| editor.saveNameEmpty | Script phải có tên. Hãy nhập tên. | Kịch bản phải có tên. Hãy nhập tên. |
| editor.saveNameTaken | Tên script đã được sử dụng. Hãy nhập tên khác. | Tên kịch bản đã được sử dụng. Hãy nhập tên khác. |
| editor.saveNoReply | Không thể lưu script: ứng dụng không phản hồi. Hãy thử lại. | Không thể lưu kịch bản: ứng dụng không phản hồi. Hãy thử lại. |
| editor.saveSessionClosed | Phiên soạn thảo script đã đóng. Hãy tiếp tục sửa và mở lại trình soạn thảo để thử lại. | Phiên soạn thảo kịch bản đã đóng. Hãy tiếp tục sửa và mở lại trình soạn thảo để thử lại. |
| editor.saveShuttingDown | Không thể lưu script khi ứng dụng đang đóng. Hãy tiếp tục sửa và thử lại. | Không thể lưu kịch bản khi ứng dụng đang đóng. Hãy tiếp tục sửa và thử lại. |
| editor.saveTitle | Chưa lưu script | Chưa lưu kịch bản |
| editor.saveTooFast | Chưa lưu được script: thay đổi quá nhanh. Dừng sửa rồi thử lại. | Chưa lưu được kịch bản: thay đổi quá nhanh. Dừng sửa rồi thử lại. |
| editor.script | Script | Kịch bản |
| editor.scriptJSON | JSON của script | JSON của kịch bản |
| error.hotkey_conflict | Hotkey trùng với script khác | Hotkey trùng với kịch bản khác |
| error.internal.editorClose | Không đóng được trình sửa script. | Không đóng được trình soạn thảo kịch bản. |
| error.internal.editorOpen | Không mở được trình sửa script | Không mở được trình soạn thảo kịch bản |
| error.internal.editorReset | Phiên sửa script đã đặt lại; các thay đổi chưa lưu đã mất. | Phiên soạn thảo kịch bản đã được đặt lại; các thay đổi chưa lưu đã mất. |
| error.name_empty | Tên script không được để trống | Tên kịch bản không được để trống |
| error.name_taken | Đã có script trùng tên | Đã có kịch bản trùng tên |
| error.save_failed | Không ghi được file script | Không ghi được tệp kịch bản |
| loader.loadingScripts | Đang tải script… | Đang tải kịch bản… |
| loader.scriptsFailed | Không tải được script: {error} | Không tải được kịch bản: {error} |
| main.deleteTitle | Xóa script | Xóa kịch bản |
| main.libraryTitle | Thư viện script | Thư viện kịch bản |
| main.noScripts | Chưa có script nào | Chưa có kịch bản nào |
| main.noScriptsHint | Tạo script đầu tiên để gán thao tác cho hotkey. | Tạo kịch bản đầu tiên để gán thao tác cho hotkey. |
| main.scriptCount | {'other': '{n} script'} | {'other': '{n} kịch bản'} |
| main.statusReady | Sẵn sàng nhận hotkey script | Chờ hotkey kịch bản |
| main.summary | {'other': '{n} script · {enabled} đang bật'} | {'other': '{n} kịch bản · {enabled} đang bật'} |
| main.title | Script | Kịch bản |
| native.editorTitle | Trình soạn thảo script | Trình soạn thảo kịch bản |
| settings.scriptsDir | Thư mục script | Thư mục kịch bản |

Fit rewording: `editor.saveFileFailed` omits “Hãy” before “kiểm tra”. The straight replacement clipped the default editor toast by 8 px; the shorter instruction retains the full disk-space and folder-permission advice.

Further fit rewordings: `main.statusReady` = “Chờ hotkey kịch bản” to keep the minimum-width status controls within the baseline width; `editor.saveFileFailed` uses the more specific “quyền ghi thư mục”, retaining the write-permission instruction while compensating for the longer notice title at minimum width.
