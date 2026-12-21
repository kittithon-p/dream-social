# MCP (Model Context Protocol) สำหรับ Dream Social: งานวิจัย

> **Verified on 2026-12-21** (Asia/Bangkok) · **Protocol revision ที่ใช้อ้างอิง: `2026-07-28` (Current)** · Go SDK: `github.com/modelcontextprotocol/go-sdk` **v1.9.1**
>
> ขอบเขต: ข้อกำหนด MCP ที่ Go backend ของ Dream Social ต้องทำตาม เพื่อเปิด MCP server ให้ ChatGPT, Claude และ MCP client อื่นใช้งานได้ ตามหัวข้อ 10 ของ [MASTER_PROMPT](../requirements/MASTER_PROMPT.md)
>
> กติกาของเอกสาร: ทุกข้ออ้างมีลิงก์แหล่งที่มา (อักษรย่อในวงเล็บเหลี่ยมชี้ไปที่ส่วน "แหล่งอ้างอิง" ท้ายไฟล์) ข้อที่ยังยืนยันจากแหล่งทางการไม่ได้จะทำเครื่องหมาย **UNVERIFIED** พร้อมบอกสิ่งที่ต้องตรวจ ส่วนข้อเสนอการออกแบบที่เราคิดเองทำเครื่องหมาย **(ข้อเสนอ)** เพื่อแยกออกจากข้อเท็จจริงในสเปก

## สรุปย่อ

1. revision ปัจจุบันของ MCP คือ `2026-07-28` [\[V\]](https://modelcontextprotocol.io/docs/2026-07-28/learn/versioning.md)[\[REL\]](https://github.com/modelcontextprotocol/modelcontextprotocol/releases) revision นี้ทำให้โปรโตคอลเป็น stateless: ไม่มี `initialize` handshake, ไม่มี `Mcp-Session-Id`, ไม่มี HTTP GET stream และไม่มี SSE resumability อีกต่อไป [\[CL\]](https://modelcontextprotocol.io/specification/2026-07-28/changelog)
2. client ตัวจริงยังไม่ได้ใช้ revision เดียวกันทั้งหมด เอกสาร auth ของ Claude อ้าง authorization spec `2025-03-26` / `2025-06-18` / `2025-11-25` [\[CL-BUILD\]](https://claude.com/docs/connectors/building) ส่วนเอกสารของ OpenAI ลิงก์ไปทั้ง `2025-11-25` และ `2026-07-28` [\[OAI-AUTH\]](https://developers.openai.com/plugins/build/auth) ดังนั้น server ของเราต้องเป็นแบบ **dual-era** คือรับทั้ง `2026-07-28` และ `2025-11-25` (รายละเอียดในหัวข้อ 2.4)
3. ใช้ official Go SDK `github.com/modelcontextprotocol/go-sdk` v1.9.1 (ออกเมื่อ 2026-12-07) ซึ่งรองรับ `2026-07-28` ตั้งแต่ v1.7.0 [\[GOREL\]](https://github.com/modelcontextprotocol/go-sdk/releases)[\[GOREADME\]](https://github.com/modelcontextprotocol/go-sdk/blob/main/README.md) และต้องเปิด `StreamableHTTPOptions.Stateless = true` เพราะ SDK รับ request `2026-07-28` เฉพาะในโหมด stateless [\[GOPROTO\]](https://github.com/modelcontextprotocol/go-sdk/blob/main/docs/protocol.md)
4. Authorization: MCP server เป็น OAuth 2.1 resource server ต้องมี Protected Resource Metadata (RFC 9728) ต้องตรวจ audience ของ token (RFC 8707) และห้ามส่งต่อ token (token passthrough) [\[AUTH\]](https://modelcontextprotocol.io/specification/2026-07-28/basic/authorization)[\[ASEC\]](https://modelcontextprotocol.io/specification/2026-07-28/basic/authorization/security-considerations) สำหรับการลงทะเบียน client ให้ใช้ **Client ID Metadata Documents (CIMD)** เป็นทางหลัก เพราะ DCR (RFC 7591) ถูก deprecate ใน `2026-07-28` [\[REG\]](https://modelcontextprotocol.io/specification/2026-07-28/basic/authorization/client-registration)[\[DEP\]](https://modelcontextprotocol.io/specification/2026-07-28/deprecated)
5. ChatGPT: ถ้าต้องเข้าถึงข้อมูลของผู้ใช้หรือเขียนข้อมูล ต้องใช้ OAuth 2.1 + PKCE `S256` ChatGPT รองรับ CIMD, DCR และ predefined client [\[OAI-AUTH\]](https://developers.openai.com/plugins/build/auth) ChatGPT ส่ง API key แบบกำหนดเองไม่ได้ และไม่รองรับ `client_credentials` [\[OAI-AUTH\]](https://developers.openai.com/plugins/build/auth) ตัวเลือก auth ที่มีคือ OAuth, No authentication และ OAuth or no authentication [\[OAI-CUSTOM\]](https://developers.openai.com/api/docs/guides/custom-mcp-server)
6. ChatGPT ถือว่าทุก tool ที่ไม่มี `readOnlyHint: true` เป็น write action และโดยค่าเริ่มต้นจะขอให้ผู้ใช้ยืนยันก่อนเรียก [\[OAI-CUSTOM\]](https://developers.openai.com/api/docs/guides/custom-mcp-server) ไม่บังคับให้มี tool `search`/`fetch` อีกแล้ว แต่ deep research และ company knowledge ใช้ได้เฉพาะ tool อ่านข้อมูลประเภท search/fetch [\[OAI-HELP\]](https://help.openai.com/en/articles/12584461-connecting-custom-mcp-servers-in-chatgpt)
7. ตามบทความ Help ของ OpenAI การเชื่อม custom MCP server "และ full MCP support" มีบน ChatGPT Business และ Enterprise/Edu (เว็บเท่านั้น) [\[OAI-HELP\]](https://help.openai.com/en/articles/12584461-connecting-custom-mcp-servers-in-chatgpt) ส่วนแผน Plus/Pro/Free เป็น **UNVERIFIED** (ดูหัวข้อ 5)
8. **(ข้อเสนอ)** แบ่ง permission เป็น OAuth scopes 6 ตัวที่ไม่ซ้อนกัน คือ `social:read`, `social:draft`, `social:schedule`, `social:approve`, `social:publish`, `social:delete` และใช้ scope เป็นเพดานสิทธิ์ที่ต้องตรวจร่วมกับ RBAC และ brand isolation ทุกครั้ง ไม่ให้ scope อย่างเดียวเป็นตัวให้สิทธิ์ [\[BP\]](https://modelcontextprotocol.io/docs/2026-07-28/tutorials/security/security_best_practices)
9. **(ข้อเสนอ)** ทุก tool ที่เปลี่ยนข้อมูลรับ `idempotency_key` และ tool ที่มีผลสูง (schedule/approve/publish/delete) รับ `dry_run` ด้วย เหตุผลหนึ่งคือใน `2026-07-28` ถ้า stream ขาด client ต้องส่ง request ใหม่ด้วย request ID ใหม่ [\[CL\]](https://modelcontextprotocol.io/specification/2026-07-28/changelog) ผลคือคำสั่งเดิมอาจถูกส่งซ้ำได้
10. Audit log ต้องบันทึก user/client/workspace/brand/tool/ผลลัพธ์ และห้ามบันทึก access token [\[OAI-MCP\]](https://developers.openai.com/plugins/build/mcp-server)[\[BP\]](https://modelcontextprotocol.io/docs/2026-07-28/tutorials/security/security_best_practices)

## 1. Protocol revisions (ตรวจเมื่อ 2026-12-21)

| Revision | สถานะ | วันที่ออก (GitHub release) | หมายเหตุ |
| - | - | - | - |
| `2026-07-28` | **Current** [\[V\]](https://modelcontextprotocol.io/docs/2026-07-28/learn/versioning.md) | 2026-07-28 [\[REL\]](https://github.com/modelcontextprotocol/modelcontextprotocol/releases) | stateless, `server/discover`, MRTR, `subscriptions/listen`, deprecate DCR/Roots/Sampling/Logging [\[CL\]](https://modelcontextprotocol.io/specification/2026-07-28/changelog) |
| `2025-11-25` | revision ก่อนหน้า | 2025-11-25 [\[REL\]](https://github.com/modelcontextprotocol/modelcontextprotocol/releases) | handshake `initialize`, sessions, GET SSE, resumability [\[SHTTP25\]](https://modelcontextprotocol.io/specification/2025-11-25/basic/transports) |
| `2025-06-18` | revision ก่อนหน้า | 2025-06-18 [\[REL\]](https://github.com/modelcontextprotocol/modelcontextprotocol/releases) | เป็น revision แรกที่กำหนด header `MCP-Protocol-Version` [\[SHTTP\]](https://modelcontextprotocol.io/specification/2026-07-28/basic/transports/streamable-http) |
| `2025-03-26` | revision ก่อนหน้า | 2025-03-26 [\[REL\]](https://github.com/modelcontextprotocol/modelcontextprotocol/releases) | เปิดตัว Streamable HTTP แทน HTTP+SSE [\[SHTTP\]](https://modelcontextprotocol.io/specification/2026-07-28/basic/transports/streamable-http) |
| `2024-11-05` | revision ก่อนหน้า | tag `2024-11-05` (2025-01-17) / `2024-11-05-final` [\[REL\]](https://github.com/modelcontextprotocol/modelcontextprotocol/releases) | HTTP+SSE transport (ปัจจุบันเป็น Deprecated) [\[DEP\]](https://modelcontextprotocol.io/specification/2026-07-28/deprecated) |

- หน้า versioning นิยามสถานะ revision ไว้ 3 แบบ: Draft = ยังไม่พร้อมใช้, Current = พร้อมใช้และอาจได้รับการเปลี่ยนแปลงที่เข้ากันได้ย้อนหลัง, Final = revision ในอดีตที่จะไม่เปลี่ยนอีก [\[V\]](https://modelcontextprotocol.io/docs/2026-07-28/learn/versioning.md) หน้านั้นระบุ Current ชัดเจนเพียง `2026-07-28` เท่านั้น การจัด revision ก่อนหน้าเป็น Final เป็นการอนุมานจากนิยามนี้
- ใน GitHub releases ยังมี tag `2024-10-07` ด้วย [\[REL\]](https://github.com/modelcontextprotocol/modelcontextprotocol/releases) **UNVERIFIED** ว่า tag นี้นับเป็น protocol revision ทางการหรือไม่ (ต้องดู release notes ของ tag นั้น) แต่ไม่กระทบงานของเรา
- มีหน้า [`/specification/draft/`](https://modelcontextprotocol.io/specification/draft/schema) อยู่บนเว็บ (พบในผลค้นหาของ site search) แสดงว่า revision ถัดไปกำลังร่าง **(ข้อเสนอ)** ห้ามใช้ฟีเจอร์จาก draft
- ฟีเจอร์ที่เป็น Deprecated ใน `2026-07-28` ได้แก่ Roots, Sampling, Logging, Dynamic Client Registration, `includeContext` บางค่า และ HTTP+SSE transport ทั้งหมดจะถูกถอดได้เร็วที่สุดใน revision แรกที่ออกในหรือหลัง 2027-07-28 ยกเว้น HTTP+SSE ซึ่งมีกำหนดถอดของตัวเอง [\[DEP\]](https://modelcontextprotocol.io/specification/2026-07-28/deprecated)

## 2. Streamable HTTP transport

### 2.1 กฎของ revision `2026-07-28`

- **Endpoint เดียว**: server ต้องมี HTTP endpoint path เดียว (MCP endpoint) ที่รับ POST เช่น `https://example.com/mcp` [\[SHTTP\]](https://modelcontextprotocol.io/specification/2026-07-28/basic/transports/streamable-http)
- **POST ทุกข้อความ**: JSON-RPC message ทุกข้อความจาก client ต้องเป็น HTTP POST ใหม่ client ต้องส่ง `Accept` ที่มีทั้ง `application/json` และ `text/event-stream` body หนึ่งอันมีได้หนึ่ง request หรือหนึ่ง notification และ client ห้ามส่ง JSON-RPC response [\[SHTTP\]](https://modelcontextprotocol.io/specification/2026-07-28/basic/transports/streamable-http)
- **Notification**: ถ้า server รับ ต้องตอบ `202 Accepted` แบบไม่มี body ถ้าไม่รับ ต้องตอบ HTTP error status เช่น `400` [\[SHTTP\]](https://modelcontextprotocol.io/specification/2026-07-28/basic/transports/streamable-http)
- **Request**: server ตอบเป็น `application/json` (object เดียว) หรือ `text/event-stream` (SSE stream ผูกกับ request นั้น) ก็ได้ และ client ต้องรองรับทั้งสองแบบ [\[SHTTP\]](https://modelcontextprotocol.io/specification/2026-07-28/basic/transports/streamable-http)
- **SSE**: บน stream ของ request หนึ่ง server ส่ง notification ที่เกี่ยวกับ request นั้นได้ เช่น `notifications/progress` แล้วตามด้วย response สุดท้าย ซึ่งควรเป็นตัวปิด stream server **ห้าม**ส่ง JSON-RPC request แยกบน stream ถ้าต้องการข้อมูลจาก client (elicitation/sampling/roots) ให้คืน `InputRequiredResult` ตามรูปแบบ MRTR แทน [\[SHTTP\]](https://modelcontextprotocol.io/specification/2026-07-28/basic/transports/streamable-http)[\[CL\]](https://modelcontextprotocol.io/specification/2026-07-28/changelog)
- server ควรส่ง header `X-Accel-Buffering: no` ตอนเปิด SSE เพื่อไม่ให้ reverse proxy อย่าง nginx บัฟเฟอร์ และสเปกแนะนำให้ส่ง SSE comment เช่น `:\r\n` เป็น keep-alive บน stream ที่เปิดนาน [\[SHTTP\]](https://modelcontextprotocol.io/specification/2026-07-28/basic/transports/streamable-http)
- **Cancellation**: ถ้า client ปิด SSE response stream server ต้องถือว่า request นั้นถูกยกเลิก และห้ามส่งข้อความเพิ่มสำหรับ request นั้น [\[SHTTP\]](https://modelcontextprotocol.io/specification/2026-07-28/basic/transports/streamable-http)
- **Change notifications**: ไม่มี HTTP GET stream แล้ว ใช้ request `subscriptions/listen` ซึ่งเป็น POST ที่ response เป็น SSE เปิดค้างไว้แทน [\[SHTTP\]](https://modelcontextprotocol.io/specification/2026-07-28/basic/transports/streamable-http)[\[CL\]](https://modelcontextprotocol.io/specification/2026-07-28/changelog)
- **ไม่มี session**: ตัด `Mcp-Session-Id` และ session ระดับโปรโตคอลออก ถ้าต้องเก็บ state ข้ามหลาย call ให้ server ออก handle เองแล้วส่งกลับมาเป็น argument ปกติของ tool [\[CL\]](https://modelcontextprotocol.io/specification/2026-07-28/changelog) server ที่รองรับเฉพาะ revision นี้ เมื่อได้ request แบบเก่า **ควร**ตอบ GET/DELETE ด้วย `405`, ไม่สนใจ `Mcp-Session-Id` (ไม่ออก ไม่ echo) และไม่สนใจ `Last-Event-ID` [\[SHTTP\]](https://modelcontextprotocol.io/specification/2026-07-28/basic/transports/streamable-http)
- **ไม่มี resumability**: ตัด `Last-Event-ID` และ SSE event ID ออก ถ้า stream ขาด request ที่ค้างอยู่จะหายไป และ client **ต้อง**ส่ง request ใหม่ด้วย request ID ใหม่ [\[CL\]](https://modelcontextprotocol.io/specification/2026-07-28/changelog)[\[SHTTP\]](https://modelcontextprotocol.io/specification/2026-07-28/basic/transports/streamable-http)

**Header ที่ต้องมีในทุก POST (`2026-07-28`)**

| Header | กฎ |
| - | - |
| `MCP-Protocol-Version` | ต้องมี และต้องตรงกับ `_meta["io.modelcontextprotocol/protocolVersion"]` ใน body ถ้าไม่ตรง ตอบ `400` + `HeaderMismatch` (`-32020`) ถ้า server ไม่รองรับเวอร์ชันนั้น ตอบ `400` + `UnsupportedProtocolVersionError` (`-32022`) พร้อมรายการเวอร์ชันที่รองรับ ถ้าไม่รู้จัก method ตอบ `404` + `-32601` [\[SHTTP\]](https://modelcontextprotocol.io/specification/2026-07-28/basic/transports/streamable-http)[\[VER\]](https://modelcontextprotocol.io/specification/2026-07-28/basic/versioning) |
| `Mcp-Method` | ต้องมีในทุก request และสะท้อนค่า `method` [\[SHTTP\]](https://modelcontextprotocol.io/specification/2026-07-28/basic/transports/streamable-http) |
| `Mcp-Name` | ต้องมีใน `tools/call`, `resources/read`, `prompts/get` และสะท้อนค่า `params.name` หรือ `params.uri` ถ้าค่าไม่ปลอดภัยสำหรับ header ให้เข้ารหัส `=?base64?...?=` [\[SHTTP\]](https://modelcontextprotocol.io/specification/2026-07-28/basic/transports/streamable-http) |
| `Mcp-Param-{Name}` | ใช้เฉพาะเมื่อ tool กำหนด `x-mcp-header` ใน `inputSchema` client ต้องรองรับ ส่วน server เลือกใช้หรือไม่ก็ได้ สเปกเตือนว่าไม่ควรใส่ `x-mcp-header` บนพารามิเตอร์ที่อ่อนไหว เพราะ intermediary มองเห็น header [\[SHTTP\]](https://modelcontextprotocol.io/specification/2026-07-28/basic/transports/streamable-http)[\[TOOLS\]](https://modelcontextprotocol.io/specification/2026-07-28/server/tools) |

server ที่อ่าน body ต้องปฏิเสธ request ที่ค่า header ไม่ตรงกับ body เพื่อป้องกันกรณีที่ load balancer route ตาม header แต่ server ทำงานตาม body [\[SHTTP\]](https://modelcontextprotocol.io/specification/2026-07-28/basic/transports/streamable-http) นอกจากนี้ทุก request ต้องส่ง protocol version และ client capabilities มาใน `_meta` ส่วน server ต้องมี RPC `server/discover` [\[CL\]](https://modelcontextprotocol.io/specification/2026-07-28/changelog)[\[VER\]](https://modelcontextprotocol.io/specification/2026-07-28/basic/versioning)

### 2.2 กฎของ revision `2025-11-25` (สำหรับ client รุ่นเก่า)

server ของเราจะต้องรองรับ client ที่ยังใช้ revision นี้ (ดู 2.4) จึงสรุปข้อแตกต่างไว้ด้วย

- endpoint เดียวรองรับทั้ง POST และ GET การเปิด GET มีไว้สำหรับ SSE stream จาก server ถ้า server ไม่เปิด stream นี้ ต้องตอบ `405` [\[SHTTP25\]](https://modelcontextprotocol.io/specification/2025-11-25/basic/transports)
- server อาจออก `MCP-Session-Id` ใน response ของ `InitializeResult` session ID ควรสุ่มแบบปลอดภัยทางคริปโตและใช้ได้เฉพาะ visible ASCII (0x21-0x7E) client ต้องส่ง session ID กลับมาในทุก request ถ้า session หมดอายุ server ต้องตอบ `404` แล้ว client ต้อง initialize ใหม่ client ปิด session ได้ด้วย HTTP DELETE [\[SHTTP25\]](https://modelcontextprotocol.io/specification/2025-11-25/basic/transports)
- `MCP-Protocol-Version` ต้องส่งในทุก request หลัง initialize ถ้า server ไม่ได้รับ header และไม่มีทางรู้เวอร์ชัน ให้ถือเป็น `2025-03-26` ถ้าเวอร์ชันไม่ถูกต้องหรือไม่รองรับ ต้องตอบ `400` [\[SHTTP25\]](https://modelcontextprotocol.io/specification/2025-11-25/basic/transports)
- Resumability: server อาจใส่ `id` ให้ SSE event แต่ละตัว client กลับมาต่อ stream ได้ด้วย GET พร้อม `Last-Event-ID` และ server ห้าม replay ข้อความของ stream อื่น [\[SHTTP25\]](https://modelcontextprotocol.io/specification/2025-11-25/basic/transports)
- ใน revision นี้ การที่ connection หลุดไม่นับเป็นการยกเลิก ถ้าจะยกเลิก client ต้องส่ง `CancelledNotification` [\[SHTTP25\]](https://modelcontextprotocol.io/specification/2025-11-25/basic/transports) (ต่างจาก `2026-07-28` ที่การปิด stream คือการยกเลิก [\[SHTTP\]](https://modelcontextprotocol.io/specification/2026-07-28/basic/transports/streamable-http))

### 2.3 Origin validation และการป้องกัน DNS rebinding

- สเปกทั้ง `2025-11-25` และ `2026-07-28` บังคับให้ server ตรวจ `Origin` header ของทุก connection ถ้ามี `Origin` แต่ค่าไม่ถูกต้อง ต้องตอบ `403` ถ้ารันบนเครื่อง (local) ควร bind เฉพาะ `127.0.0.1` และควรมี authentication ทุก connection [\[SHTTP\]](https://modelcontextprotocol.io/specification/2026-07-28/basic/transports/streamable-http) [\[SHTTP25\]](https://modelcontextprotocol.io/specification/2025-11-25/basic/transports)
- Go SDK: ค่าเริ่มต้นของ `StreamableHTTPHandler` จะตอบ `403` ให้ request ที่เข้ามาทาง loopback address แต่มี `Host` ที่ไม่ใช่ localhost (ปิดได้ด้วย `DisableLocalhostProtection`) [\[GOSTREAM\]](https://github.com/modelcontextprotocol/go-sdk/blob/main/mcp/streamable.go) ฟิลด์ `StreamableHTTPOptions.CrossOriginProtection` ถูก deprecate แล้ว SDK แนะนำให้ห่อ handler ด้วย `http.NewCrossOriginProtection()` แทน [\[GOSTREAM\]](https://github.com/modelcontextprotocol/go-sdk/blob/main/mcp/streamable.go)
- ข้อควรรู้เกี่ยวกับ `http.CrossOriginProtection` ของ Go: ปล่อยผ่าน GET/HEAD/OPTIONS เสมอ ปล่อยผ่าน request ที่ไม่มีทั้ง `Sec-Fetch-Site` และ `Origin` (ถือว่าไม่ใช่เบราว์เซอร์) และยอมรับ `Origin` ที่ host ตรงกับ `Host` หรืออยู่ใน `AddTrustedOrigin` [\[GOCSRF\]](https://github.com/golang/go/blob/master/src/net/http/csrf.go)
- **(ข้อเสนอ)** เพิ่ม middleware ของเราเองที่ตรวจตรงตามสเปก: ถ้ามี `Origin` และไม่อยู่ใน allowlist ของ deployment (เช่น origin ของ dashboard) ให้ตอบ `403` ทันที ส่วน request จาก ChatGPT/Claude เป็น server-to-server จาก cloud ของผู้ให้บริการ [\[CL-HELP\]](https://support.claude.com/en/articles/11175166-get-started-with-custom-connectors-using-remote-mcp) **UNVERIFIED**: ยังไม่มีเอกสารบอกว่า client เหล่านี้ส่ง `Origin` มาหรือไม่ ต้องจับ header จริงจาก log ตอนทดสอบ
- ตั้ง `MaxRequestBodyBytes` ตามขนาดที่ต้องใช้ (ค่าเริ่มต้นของ SDK คือ 4 MiB) [\[GOSTREAM\]](https://github.com/modelcontextprotocol/go-sdk/blob/main/mcp/streamable.go)

### 2.4 การรองรับหลาย revision (dual-era)

- server ที่รองรับเฉพาะ `2026-07-28` จะใช้กับ client รุ่น legacy ไม่ได้ ตาม compatibility matrix ผลคือ "Legacy → Modern = Fails" ส่วน server แบบ dual-era ใช้ได้กับทั้งสองแบบ [\[VER\]](https://modelcontextprotocol.io/specification/2026-07-28/basic/versioning)
- เอกสาร auth ของ Claude ระบุว่าตามสเปก authorization `2025-03-26`, `2025-06-18` และ `2025-11-25` [\[CL-BUILD\]](https://claude.com/docs/connectors/building) ส่วนเอกสาร Plugins ของ OpenAI ลิงก์ไปยังสเปก `2025-11-25` เป็นหลัก และอ้าง `2026-07-28` เฉพาะเรื่อง `iss` validation [\[OAI-AUTH\]](https://developers.openai.com/plugins/build/auth) **UNVERIFIED**: `MCP-Protocol-Version` ที่ ChatGPT และ Claude ส่งมาจริงในปัจจุบัน ให้เก็บจาก log ระหว่างทดสอบ
- Go SDK รองรับ `2026-07-28, 2025-11-25, 2025-06-18, 2025-03-26, 2024-11-05` ตั้งแต่ v1.7.0 [\[GOREADME\]](https://github.com/modelcontextprotocol/go-sdk/blob/main/README.md) โดยดูว่า client เปิดการเชื่อมต่อแบบไหนแล้วเลือก lifecycle ให้เอง (`_meta` ต่อ request หรือ `initialize`) [\[GOPROTO\]](https://github.com/modelcontextprotocol/go-sdk/blob/main/docs/protocol.md)
- request ของ `2026-07-28` จะถูกรับก็ต่อเมื่อเปิด `StreamableHTTPOptions.Stateless = true` [\[GOPROTO\]](https://github.com/modelcontextprotocol/go-sdk/blob/main/docs/protocol.md) โหมด stateless ไม่ตรวจ `Mcp-Session-Id` และสร้าง session ชั่วคราวให้แต่ละ request ส่วน GET และ DELETE จะได้ `405` [\[GOSTREAM\]](https://github.com/modelcontextprotocol/go-sdk/blob/main/mcp/streamable.go) ตัวอย่าง Go ใน Plugins docs ของ OpenAI ก็ตั้ง `Stateless: true, JSONResponse: true` [\[OAI-MCP\]](https://developers.openai.com/plugins/build/mcp-server)
- จำกัดเวอร์ชันที่ server ประกาศได้ด้วย `ServerOptions.SupportedProtocolVersions` ซึ่งจำกัดให้แคบลงได้อย่างเดียว ขยายไม่ได้ [\[GOPROTO\]](https://github.com/modelcontextprotocol/go-sdk/blob/main/docs/protocol.md) [\[GOSRV\]](https://github.com/modelcontextprotocol/go-sdk/blob/main/docs/server.md) **(ข้อเสนอ)** ช่วงแรกอย่าจำกัด ให้ log เวอร์ชันที่ client ส่งมาก่อน แล้วค่อยจำกัดเหลือ `2026-07-28`, `2025-11-25`, `2025-06-18` เมื่อมีข้อมูลจริง
- ไม่ต้องเปิด HTTP+SSE transport (`2024-11-05`) เพราะเป็น Deprecated แล้ว [\[DEP\]](https://modelcontextprotocol.io/specification/2026-07-28/deprecated) ทั้ง ChatGPT และ Claude ยังรองรับ SSE แบบเก่า แต่ก็รองรับ Streamable HTTP ด้วย [\[OAI-CUSTOM\]](https://developers.openai.com/api/docs/guides/custom-mcp-server) [\[CL-BUILD\]](https://claude.com/docs/connectors/building)

## 3. Authorization (revision `2026-07-28`)

### 3.1 บทบาทและภาพรวม

- สเปกให้ authorization เป็น OPTIONAL แต่ถ้าใช้ HTTP transport แล้วรองรับ auth ก็ SHOULD ทำตามสเปกนี้ [\[AUTH\]](https://modelcontextprotocol.io/specification/2026-07-28/basic/authorization)
- MCP server ที่ป้องกันข้อมูลทำหน้าที่เป็น **OAuth 2.1 resource server** MCP client เป็น OAuth 2.1 client และ authorization server (AS) จะอยู่ใน host เดียวกับ resource server หรือแยกกันก็ได้ [\[AUTH\]](https://modelcontextprotocol.io/specification/2026-07-28/basic/authorization)
- สเปกนี้อิงมาตรฐาน OAuth 2.1 draft-13, RFC 6750, RFC 8414, RFC 7591, RFC 8707, RFC 9728, RFC 9207, CIMD draft-00 และ OIDC Discovery/Registration [\[AUTH\]](https://modelcontextprotocol.io/specification/2026-07-28/basic/authorization)

### 3.2 Protected Resource Metadata (RFC 9728) และ discovery

- MCP server **ต้อง**มี Protected Resource Metadata และ document นั้นต้องมี `authorization_servers` อย่างน้อยหนึ่งค่า [\[AUTH\]](https://modelcontextprotocol.io/specification/2026-07-28/basic/authorization) [\[ASD\]](https://modelcontextprotocol.io/specification/2026-07-28/basic/authorization/authorization-server-discovery)
- วิธีบอกตำแหน่ง metadata ให้ client รู้ เลือกได้หนึ่งแบบ: (1) ใส่ `WWW-Authenticate: Bearer resource_metadata="…"` ใน response `401` หรือ (2) เปิด well-known URI แบบแทรก path เช่น `/.well-known/oauth-protected-resource/mcp` หรือที่ root `/.well-known/oauth-protected-resource` [\[ASD\]](https://modelcontextprotocol.io/specification/2026-07-28/basic/authorization/authorization-server-discovery) client ต้องรองรับทั้งสองแบบ [\[ASD\]](https://modelcontextprotocol.io/specification/2026-07-28/basic/authorization/authorization-server-discovery)
- AS ต้องมี discovery แบบ RFC 8414 (`/.well-known/oauth-authorization-server`) หรือ OIDC Discovery (`/.well-known/openid-configuration`) อย่างน้อยหนึ่งแบบ client ต้องลอง endpoint ตามลำดับที่สเปกกำหนด และต้องตรวจว่า `issuer` ใน document ตรงกับ issuer ที่ใช้สร้าง URL ทุกตัวอักษร [\[AUTH\]](https://modelcontextprotocol.io/specification/2026-07-28/basic/authorization) [\[ASD\]](https://modelcontextprotocol.io/specification/2026-07-28/basic/authorization/authorization-server-discovery)
- Claude ใช้ **เฉพาะ entry แรก** ของ `authorization_servers` [\[CL-AUTH\]](https://claude.com/docs/connectors/building/authentication) OpenAI ให้ใส่ `issuer` ตัวเดียวกับใน AS metadata [\[OAI-AUTH\]](https://developers.openai.com/plugins/build/auth) ตัวอย่างใน docs ของ Go SDK ใส่ URL ของ `.well-known/openid-configuration` ลงใน `AuthorizationServers` [\[GOPROTO\]](https://github.com/modelcontextprotocol/go-sdk/blob/main/docs/protocol.md) ซึ่งไม่ตรงกับคำแนะนำนี้ **(ข้อเสนอ)** ให้ใส่ issuer identifier

### 3.3 Client registration: CIMD, pre-registration, DCR

- ลำดับที่ client ควรใช้: pre-registered ก่อน ถัดมาคือ CIMD (เมื่อ AS ประกาศ `client_id_metadata_document_supported`) ถัดมาคือ DCR (เมื่อมี `registration_endpoint`) และสุดท้ายคือให้ผู้ใช้กรอกเอง [\[REG\]](https://modelcontextprotocol.io/specification/2026-07-28/basic/authorization/client-registration)
- **CIMD**: client ใช้ HTTPS URL เป็น `client_id` URL นั้นชี้ไปที่ JSON metadata ซึ่งต้องมีอย่างน้อย `client_id`, `client_name`, `redirect_uris` ฝั่ง AS ต้องตรวจว่า `client_id` ใน document ตรงกับ URL และต้องตรวจ redirect URI ที่ส่งมากับ metadata ควร cache ตาม HTTP cache header และควรระวัง SSRF [\[REG\]](https://modelcontextprotocol.io/specification/2026-07-28/basic/authorization/client-registration) [\[ASEC\]](https://modelcontextprotocol.io/specification/2026-07-28/basic/authorization/security-considerations)
- **DCR (RFC 7591)**: ถูก **deprecate ใน `2026-07-28`** แต่ยังคงอยู่ในสเปกอย่างน้อย 12 เดือน และจะถอดได้เร็วที่สุดใน revision แรกที่ออกในหรือหลัง 2027-07-28 [\[REG\]](https://modelcontextprotocol.io/specification/2026-07-28/basic/authorization/client-registration) [\[DEP\]](https://modelcontextprotocol.io/specification/2026-07-28/deprecated) client ที่ใช้ DCR ต้องส่ง `application_type` [\[REG\]](https://modelcontextprotocol.io/specification/2026-07-28/basic/authorization/client-registration)
- ทั้ง ChatGPT และ Claude ยังรองรับ DCR และ CIMD [\[OAI-AUTH\]](https://developers.openai.com/plugins/build/auth) [\[CL-AUTH\]](https://claude.com/docs/connectors/building/authentication) ข้อสังเกตจากเอกสารของ Claude: DCR ทำให้ Claude ลงทะเบียน client ใหม่ทุกครั้งที่เชื่อมต่อใหม่ ส่วน CIMD ไม่ต้องลงทะเบียน [\[CL-AUTH\]](https://claude.com/docs/connectors/building/authentication) เอกสารของ OpenAI บอกว่า ChatGPT ทำ DCR ครั้งเดียวต่อการเชื่อมต่อ [\[OAI-AUTH\]](https://developers.openai.com/plugins/build/auth)

### 3.4 Resource Indicators (RFC 8707) และการตรวจ audience

- client **ต้อง**ส่ง `resource` ทั้งใน authorization request และ token request ค่าที่ส่งคือ canonical URI ของ MCP server เช่น `https://mcp.example.com/mcp` (ห้ามมี fragment และควรไม่มี trailing slash) [\[AUTH\]](https://modelcontextprotocol.io/specification/2026-07-28/basic/authorization)
- server **ต้อง**ตรวจว่า token ออกมาให้ server ตัวนี้ (audience) ถ้าไม่ผ่านหรือหมดอายุ ตอบ `401` server ต้องไม่รับหรือส่งต่อ token อื่น [\[AUTH\]](https://modelcontextprotocol.io/specification/2026-07-28/basic/authorization) [\[ASEC\]](https://modelcontextprotocol.io/specification/2026-07-28/basic/authorization/security-considerations)
- OpenAI แนะนำให้ AS คัดลอกค่า `resource` ไปไว้ใน `aud` ของ access token [\[OAI-AUTH\]](https://developers.openai.com/plugins/build/auth) Claude กำหนดว่า `resource` ใน PRM ต้องตรงกับ URL ที่ผู้ใช้กรอก รวมทั้ง path [\[CL-AUTH\]](https://claude.com/docs/connectors/building/authentication)
- token ต้องส่งใน `Authorization: Bearer` ของทุก HTTP request และห้ามอยู่ใน query string [\[AUTH\]](https://modelcontextprotocol.io/specification/2026-07-28/basic/authorization)

### 3.5 PKCE, `iss` (RFC 9207) และ refresh token

- client **ต้อง**ใช้ PKCE `S256` ถ้า AS metadata ไม่มี `code_challenge_methods_supported` client ต้องไม่ทำต่อ [\[ASEC\]](https://modelcontextprotocol.io/specification/2026-07-28/basic/authorization/security-considerations) OpenAI ยืนยันว่าถ้า AS ไม่ประกาศ `S256` ChatGPT จะไม่รองรับ server นั้น [\[OAI-AUTH\]](https://developers.openai.com/plugins/build/auth) Claude ส่ง `code_challenge_method=S256` ทุกครั้ง [\[CL-AUTH\]](https://claude.com/docs/connectors/building/authentication)
- AS **ควร**ส่ง `iss` ใน authorization response (รวมถึง error response) และถ้าส่ง ต้องประกาศ `authorization_response_iss_parameter_supported: true` [\[AUTH\]](https://modelcontextprotocol.io/specification/2026-07-28/basic/authorization) ถ้า AS ทำครบ ChatGPT จะใช้ redirect URI แบบคงที่ [\[OAI-AUTH\]](https://developers.openai.com/plugins/build/auth)
- AS ควรออก access token อายุสั้น และต้อง rotate refresh token ของ public client [\[ASEC\]](https://modelcontextprotocol.io/specification/2026-07-28/basic/authorization/security-considerations) MCP server **ไม่ควร**ใส่ `offline_access` ใน `WWW-Authenticate` หรือใน `scopes_supported` ของ PRM [\[AUTH\]](https://modelcontextprotocol.io/specification/2026-07-28/basic/authorization) แต่ทั้ง ChatGPT และ Claude จะขอ `offline_access` ก็ต่อเมื่อ **AS metadata** ประกาศไว้ใน `scopes_supported` [\[OAI-HELP\]](https://help.openai.com/en/articles/12584461-connecting-custom-mcp-servers-in-chatgpt) [\[CL-AUTH\]](https://claude.com/docs/connectors/building/authentication) ดังนั้นให้ประกาศ `offline_access` ไว้ที่ AS เท่านั้น
- endpoint ของ AS ทุกตัวต้องเป็น HTTPS และ redirect URI ต้องเป็น localhost หรือ HTTPS [\[ASEC\]](https://modelcontextprotocol.io/specification/2026-07-28/basic/authorization/security-considerations)

### 3.6 Scopes, error และ step-up

- ใน `401` server ควรใส่ `scope` ใน `WWW-Authenticate` ถ้าไม่ใส่ client จะใช้ `scopes_supported` ใน PRM แทน สเปกตั้งใจให้ `scopes_supported` เป็นชุด scope ขั้นต่ำ [\[AUTH\]](https://modelcontextprotocol.io/specification/2026-07-28/basic/authorization)
- รหัส error: `401` = ต้อง auth หรือ token ไม่ถูกต้อง, `403` = scope ไม่พอหรือไม่มีสิทธิ์, `400` = request ผิดรูป [\[AUTH\]](https://modelcontextprotocol.io/specification/2026-07-28/basic/authorization)
- Step-up: ตอบ `403` พร้อม `WWW-Authenticate: Bearer error="insufficient_scope", scope="…", resource_metadata="…"` และควรรวมทุก scope ที่ operation นั้นต้องใช้ใน challenge เดียว server ต้องคำนึงถึงลำดับชั้นของ scope (scope hierarchy) ถ้ามี [\[AUTH\]](https://modelcontextprotocol.io/specification/2026-07-28/basic/authorization)
- ใน Go SDK `auth.RequireBearerToken` ตอบ `401 invalid_token` เมื่อ token หมดอายุหรือไม่มี และตอบ `403 insufficient_scope` เมื่อขาด scope ที่ระบุใน `RequireBearerTokenOptions.Scopes` (ตรวจ scope นี้กับทุก request) ถ้า verifier คืน `ErrForbidden` จะได้ `403` ที่ไม่มี OAuth error code ซึ่งตั้งใจไม่ให้ client เริ่ม step-up [\[GOAUTH\]](https://github.com/modelcontextprotocol/go-sdk/blob/main/auth/auth.go)

## 4. Tools: schema, structured output, annotations, errors, pagination

### 4.1 Tool definition

- ฟิลด์ของ tool: `name`, `title`, `description`, `icons`, `inputSchema` (บังคับ), `outputSchema` (ไม่บังคับ) และ `annotations` [\[TOOLS\]](https://modelcontextprotocol.io/specification/2026-07-28/server/tools)
- `inputSchema` ต้องเป็น JSON Schema object (ห้ามเป็น `null`) และ root ต้องเป็น `type: "object"` ถ้าไม่ระบุ `$schema` จะถือเป็น JSON Schema 2020-12 ถ้า tool ไม่มีพารามิเตอร์ สเปกแนะนำให้ใช้ `{ "type": "object", "additionalProperties": false }` [\[TOOLS\]](https://modelcontextprotocol.io/specification/2026-07-28/server/tools) [\[SCHEMA\]](https://github.com/modelcontextprotocol/modelcontextprotocol/blob/main/schema/2026-07-28/schema.ts) revision `2026-07-28` เปิดให้ใช้ keyword ใดก็ได้ของ JSON Schema 2020-12 (รวม `$ref`, `oneOf`) [\[CL\]](https://modelcontextprotocol.io/specification/2026-07-28/changelog) [\[SCHEMA\]](https://github.com/modelcontextprotocol/modelcontextprotocol/blob/main/schema/2026-07-28/schema.ts)
- ชื่อ tool ควรยาว 1-128 ตัว และใช้ได้เฉพาะ `A-Z a-z 0-9 _ - .` [\[TOOLS\]](https://modelcontextprotocol.io/specification/2026-07-28/server/tools) ถ้าจะลง Claude Directory ต้องไม่เกิน 64 ตัว [\[CL-REVIEW\]](https://claude.com/docs/connectors/building/review-criteria) **(ข้อเสนอ)** ใช้ snake_case ไม่เกิน 64 ตัว ซึ่งชื่อใน MASTER_PROMPT ทุกตัวผ่านเกณฑ์นี้ [\[MP\]](../requirements/MASTER_PROMPT.md)
- `tools/list` ต้องไม่เปลี่ยนตาม connection แต่เปลี่ยนตาม authorization ของ request ได้ server ควรคืน tool ในลำดับเดิมทุกครั้ง (deterministic) [\[TOOLS\]](https://modelcontextprotocol.io/specification/2026-07-28/server/tools) ผลของ `tools/list` ใน `2026-07-28` ต้องมี `ttlMs` และ `cacheScope` [\[CL\]](https://modelcontextprotocol.io/specification/2026-07-28/changelog) Go SDK มี hook `ServerOptions.SetCacheable` ไว้ตั้งค่าเหล่านี้ ค่า default ของ `cacheScope` คือ `public` [\[GOREL\]](https://github.com/modelcontextprotocol/go-sdk/releases) [\[GOSRV-SRC\]](https://github.com/modelcontextprotocol/go-sdk/blob/main/mcp/server.go)

### 4.2 `outputSchema` และ `structuredContent`

- ถ้ากำหนด `outputSchema` server **ต้อง**คืน `structuredContent` ที่ตรงกับ schema และ client **ควร** validate [\[TOOLS\]](https://modelcontextprotocol.io/specification/2026-07-28/server/tools)
- ใน `2026-07-28` `structuredContent` เป็น JSON value ชนิดใดก็ได้ [\[TOOLS\]](https://modelcontextprotocol.io/specification/2026-07-28/server/tools) [\[CL\]](https://modelcontextprotocol.io/specification/2026-07-28/changelog) เพื่อให้ client รุ่นเก่าใช้ได้ tool ที่คืน structured content ควรใส่ JSON แบบ serialize ไว้ใน `TextContent` ด้วย [\[TOOLS\]](https://modelcontextprotocol.io/specification/2026-07-28/server/tools) OpenAI ใช้รูปแบบเดียวกันกับ `search`/`fetch` [\[OAI-APIMCP\]](https://developers.openai.com/api/docs/mcp) **(ข้อเสนอ)** ให้ output เป็น object เสมอ เพราะ changelog ระบุว่า revision นี้คือ revision ที่ผ่อนเกณฑ์ ("loosen") ซึ่งแปลว่า revision ก่อนหน้าเข้มกว่า [\[CL\]](https://modelcontextprotocol.io/specification/2026-07-28/changelog)
- Go SDK: ถ้าใช้ `mcp.AddTool[In, Out]` SDK จะสร้าง input/output schema จาก type, validate argument, unmarshal เข้า `In`, marshal `Out` ใส่ `StructuredContent` และ `Content`, validate output และถ้า handler คืน `error` ปกติ จะตั้ง `IsError=true` ให้ [\[GOSRV\]](https://github.com/modelcontextprotocol/go-sdk/blob/main/docs/server.md) SDK ใช้ `github.com/google/jsonschema-go` ซึ่งรองรับเฉพาะ draft 2020-12 [\[GOTYPES\]](https://github.com/modelcontextprotocol/go-sdk/blob/main/mcp/protocol.go) ตั้งแต่ v1.9.0 SDK ไม่ใส่ structured output ใน error result [\[GOREL\]](https://github.com/modelcontextprotocol/go-sdk/releases)

### 4.3 Annotations

| Annotation | ความหมาย | Default |
| - | - | - |
| `title` | ชื่อสำหรับแสดงผล | - |
| `readOnlyHint` | tool ไม่เปลี่ยนสภาพแวดล้อม | `false` |
| `destructiveHint` | tool อาจทำการแก้ไขแบบทำลายข้อมูล (มีผลเฉพาะเมื่อ `readOnlyHint == false`) | `true` |
| `idempotentHint` | เรียกซ้ำด้วย argument ชุดเดิมแล้วไม่เกิดผลเพิ่ม (มีผลเฉพาะเมื่อ `readOnlyHint == false`) | `false` |
| `openWorldHint` | tool ติดต่อกับ entity ภายนอกแบบเปิด | `true` |

ที่มาของตาราง: [\[SCHEMA\]](https://github.com/modelcontextprotocol/modelcontextprotocol/blob/main/schema/2026-07-28/schema.ts)

- client **ต้อง**ถือว่า annotation ไม่น่าเชื่อถือ ยกเว้นมาจาก server ที่เชื่อถือได้ [\[TOOLS\]](https://modelcontextprotocol.io/specification/2026-07-28/server/tools) ดังนั้น annotation ใช้แทนการตรวจสิทธิ์ฝั่ง server ไม่ได้ [\[OAI-MCP\]](https://developers.openai.com/plugins/build/mcp-server)
- ใน Go SDK `ReadOnlyHint` และ `IdempotentHint` เป็น `bool` แต่ `DestructiveHint` และ `OpenWorldHint` เป็น `*bool` ถ้าไม่ set ค่า field จะไม่ถูก serialize และ client จะใช้ค่า default `true` [\[GOTYPES\]](https://github.com/modelcontextprotocol/go-sdk/blob/main/mcp/protocol.go) ดังนั้นต้องกำหนดค่าเองให้ครบทุก tool
- เกณฑ์ของ OpenAI: `readOnlyHint: true` ใช้ได้เฉพาะ tool ที่เปลี่ยน state ไม่ได้เลย, `destructiveHint: true` เมื่อผลลัพธ์ย้อนกลับไม่ได้หรือย้อนยาก (รวมถึงการลบ, การเขียนทับ, การส่งข้อความที่ยกเลิกไม่ได้ แม้จะเกิดเฉพาะบางโหมดหรือผ่านค่า default), `openWorldHint: false` ใช้ได้ถ้า tool ทำงานในบัญชีหรือ workspace ที่มีขอบเขตชัด [\[OAI-MCP\]](https://developers.openai.com/plugins/build/mcp-server) [\[OAI-REVIEW\]](https://developers.openai.com/plugins/deploy/app-review) ตอนรีวิว คำอธิบาย (justification) แทนค่า annotation ที่ server ประกาศไม่ได้ [\[OAI-REVIEW\]](https://developers.openai.com/plugins/deploy/app-review)
- เกณฑ์ของ Claude Directory: ทุก tool ต้องมี `title` และ hint ที่เกี่ยวข้อง (`readOnlyHint: true` สำหรับ tool อ่าน, `destructiveHint: true` สำหรับ tool ที่แก้หรือลบข้อมูล) Claude ใช้ค่าเหล่านี้ตัดสินว่าจะขอให้ผู้ใช้ยืนยันหรือไม่ [\[CL-REVIEW\]](https://claude.com/docs/connectors/building/review-criteria)

### 4.4 การรายงาน error

- **Protocol error** (JSON-RPC `error`): ใช้กับ tool ที่ไม่มีอยู่, request ที่ไม่ตรง `CallToolRequest` และ server error เช่น `-32602 Unknown tool` [\[TOOLS\]](https://modelcontextprotocol.io/specification/2026-07-28/server/tools)
- **Tool execution error** (`result.isError: true` + ข้อความที่ model นำไปแก้ไขได้): ใช้กับ API ภายนอกล้มเหลว, input ไม่ผ่าน validation (เช่น วันที่ผิดรูปแบบ) และ business logic error client **ควร**ส่ง error ประเภทนี้กลับให้ model เพื่อให้แก้ตัวเองได้ [\[TOOLS\]](https://modelcontextprotocol.io/specification/2026-07-28/server/tools)
- ช่วง error code: `-32000..-32019` ให้ implementation กำหนดเอง ส่วน `-32020..-32099` สเปกจองไว้ ใน revision นี้ resource-not-found เปลี่ยนเป็น `-32602` [\[CL\]](https://modelcontextprotocol.io/specification/2026-07-28/changelog)
- ถ้า handle หมดอายุหรือไม่รู้จัก ควรคืน tool execution error ที่บอกเหตุผลชัดเจน เพื่อให้ model สร้าง handle ใหม่ได้ [\[TOOLS\]](https://modelcontextprotocol.io/specification/2026-07-28/server/tools)
- เรื่อง auth error ChatGPT กับ Claude ต้องการคนละแบบ: ChatGPT จะแสดง UI ให้เชื่อมบัญชีได้เมื่อมี `securitySchemes` ใน `_meta` ของ tool **และ** tool result มี `isError` พร้อม `_meta["mcp/www_authenticate"]` ที่ใส่ `error` และ `error_description` [\[OAI-AUTH\]](https://developers.openai.com/plugins/build/auth) ส่วน Claude จะเริ่ม sign-in เฉพาะเมื่อ HTTP response เป็น `401` และมี `WWW-Authenticate` และเอกสารห้ามห่อการปฏิเสธไว้ใน tool error ที่ตอบ `200` [\[CL-LAZY\]](https://claude.com/docs/connectors/building/lazy-authentication) [\[CL-AUTH\]](https://claude.com/docs/connectors/building/authentication) วิธีจัดการอยู่ในหัวข้อ 8.2

### 4.5 Pagination

- MCP ใช้ cursor แบบ opaque ไม่ใช้เลขหน้า server เป็นผู้กำหนดขนาดหน้า ถ้ายังมีข้อมูลต่อจะมี `nextCursor` ใช้ได้กับ `tools/list`, `resources/list`, `resources/templates/list`, `prompts/list` cursor ที่ไม่ถูกต้องควรได้ `-32602` server ควรให้ cursor คงที่ (stable) [\[PAG\]](https://modelcontextprotocol.io/specification/2026-07-28/server/utilities/pagination)
- Go SDK ทำ pagination ให้อัตโนมัติ และปรับขนาดหน้าได้ด้วย `ServerOptions.PageSize` [\[GOSRV\]](https://github.com/modelcontextprotocol/go-sdk/blob/main/docs/server.md)
- pagination ข้างต้นเป็นของ list method ระดับโปรโตคอล ไม่ครอบคลุมผลลัพธ์ของ tool **(ข้อเสนอ)** tool อย่าง `list_posts` และ `list_media` ใช้รูปแบบเดียวกัน คือรับ argument `cursor` และ `limit` (สูงสุดราว 50) แล้วคืน `next_cursor` cursor ให้เข้ารหัสหรือ sign และผูกกับ user/brand เหตุผลคือ claude.ai จำกัดขนาด tool result ไว้ราว 150,000 ตัวอักษร และ timeout 240 วินาทีต่อ tool call [\[CL-BUILD\]](https://claude.com/docs/connectors/building)

## 5. ChatGPT: สิ่งที่ต้องมีและสิ่งที่รองรับ (ตรวจเมื่อ 2026-12-21)

### 5.1 การเชื่อมต่อและ transport

- เพิ่ม server ได้ที่ ChatGPT Plugins → **Add custom MCP server** โดยใส่ URL ของ HTTPS endpoint สาธารณะ (รวม path `/mcp`) หรือเลือก **Secure MCP Tunnel** [\[OAI-CUSTOM\]](https://developers.openai.com/api/docs/guides/custom-mcp-server) [\[OAI-CONNECT\]](https://developers.openai.com/plugins/deploy/connect-chatgpt) ใน Plugins experience ปัจจุบันไม่ต้องเปิด Developer Mode แล้ว แต่ต้องยืนยัน risk warning ทุกครั้งที่เพิ่ม server [\[OAI-HELP\]](https://help.openai.com/en/articles/12584461-connecting-custom-mcp-servers-in-chatgpt)
- Protocol ที่รองรับคือ "SSE and streaming HTTP" [\[OAI-CUSTOM\]](https://developers.openai.com/api/docs/guides/custom-mcp-server) ถ้าจะส่ง plugin สาธารณะ ต้องใช้ Streamable HTTP ที่ URL คงที่บน HTTPS สาธารณะ และใช้ tunnel หรือ endpoint ชั่วคราวไม่ได้ [\[OAI-MCP\]](https://developers.openai.com/plugins/build/mcp-server) [\[OAI-REVIEW\]](https://developers.openai.com/plugins/deploy/app-review)
- ChatGPT เชื่อมต่อกับ local MCP server โดยตรงไม่ได้ ถ้า server อยู่ใน private network หรือ on-premises ให้ใช้ Secure MCP Tunnel [\[OAI-HELP\]](https://help.openai.com/en/articles/12584461-connecting-custom-mcp-servers-in-chatgpt) ข้อนี้สำคัญกับ Dream Social ที่เป็นระบบ self-hosted
- ถ้าต้องการยืนยันว่า request มาจาก ChatGPT จริง ให้ใช้ mTLS (ChatGPT แสดง client certificate ของ OpenAI ที่มี SAN `mtls.prod.connectors.openai.com`) หรือ allowlist IP egress ของ OpenAI ได้ แต่ทั้งสองอย่างใช้แทน OAuth ไม่ได้ [\[OAI-AUTH\]](https://developers.openai.com/plugins/build/auth) [\[OAI-MCP\]](https://developers.openai.com/plugins/build/mcp-server)

### 5.2 Authentication

- ตัวเลือก auth ใน ChatGPT มี **OAuth**, **No authentication** และ **OAuth or no authentication** ในแบบ mixed, `initialize` และ `tools/list` ไม่ต้อง auth ส่วนแต่ละ tool ใช้ OAuth หรือไม่ ขึ้นกับ `securitySchemes` ใน metadata ของ tool [\[OAI-CUSTOM\]](https://developers.openai.com/api/docs/guides/custom-mcp-server)
- server ที่เปิดข้อมูลเฉพาะลูกค้าหรือมี write action **ควร** authenticate ผู้ใช้ และถ้า authenticate ก็ต้องทำ OAuth 2.1 ตาม MCP authorization spec [\[OAI-AUTH\]](https://developers.openai.com/plugins/build/auth)
- **API key ใช้ไม่ได้**: ChatGPT ไม่รองรับ OAuth grant แบบ machine-to-machine (client credentials, service account, JWT bearer assertion) และส่ง API key หรือ mTLS certificate ของลูกค้าเองไม่ได้ [\[OAI-AUTH\]](https://developers.openai.com/plugins/build/auth)
- สิ่งที่ต้องเตรียมฝั่งเรา [\[OAI-AUTH\]](https://developers.openai.com/plugins/build/auth):
  - PRM ที่ `/.well-known/oauth-protected-resource` (หรือส่งผ่าน `WWW-Authenticate` ใน `401`) โดย `resource` ต้องเป็น canonical HTTPS URL ChatGPT จะส่งค่านี้ไปเป็นพารามิเตอร์ `resource`
  - AS metadata (RFC 8414 หรือ OIDC) ที่มี `issuer`, `authorization_endpoint`, `token_endpoint`, `code_challenge_methods_supported: ["S256"]` (ขาดไม่ได้) และ `token_endpoint_auth_methods_supported` ถ้ารองรับ CIMD ให้ใส่ `client_id_metadata_document_supported: true` ถ้ารองรับ DCR ให้ใส่ `registration_endpoint`
  - CIMD: ChatGPT ใช้ `client_id` = `https://chatgpt.com/oauth/client.json` (เมื่อ AS ผ่านเงื่อนไข `iss`) หรือแบบ `https://chatgpt.com/oauth/{callback_id}/client.json` และรองรับ token endpoint auth แบบ `none` และ `private_key_jwt` (JWKS อยู่ที่ `/oauth/jwks.json`)
  - Redirect URI: `https://chatgpt.com/connector_platform_oauth_redirect` (เมื่อผ่านเงื่อนไข `iss`) หรือ `https://chatgpt.com/connector/oauth/{callback_id}` ให้คัดลอกค่าจริงจากหน้าจัดการ server
  - คัดลอก `resource` ไปใส่ใน `aud` ของ token แล้วตรวจ signature, `iss`, `aud`, `exp`/`nbf` และ scope ในทุก request ถ้าไม่ผ่าน ตอบ `401` พร้อม `WWW-Authenticate`
  - ถ้า AS ประกาศ OIDC scopes (`openid`, `email`, `profile`) ChatGPT จะขอ scope เหล่านั้นโดยอัตโนมัติ จึงต้องเปิดใช้ scope ทุกตัวที่ประกาศ
- ถ้าต้องการ refresh token ให้ AS ประกาศ `offline_access` และออก refresh token ถ้าไม่ทำ ผู้ใช้อาจต้อง login ใหม่เมื่อ token หมดอายุ [\[OAI-HELP\]](https://help.openai.com/en/articles/12584461-connecting-custom-mcp-servers-in-chatgpt)
- เมื่อ ChatGPT ขอ scope เพิ่ม จะทำ reauthorization และอาจส่ง `id_token_hint` มาด้วย [\[OAI-AUTH\]](https://developers.openai.com/plugins/build/auth) แปลว่า ChatGPT ขอ scope เพิ่มทีหลังได้

### 5.3 การยืนยัน write action

- **Write action ต้องให้ผู้ใช้ยืนยันโดยค่าเริ่มต้น** ChatGPT ดู `readOnlyHint` และถือว่าทุก tool ที่ไม่มี hint นี้เป็น write action [\[OAI-CUSTOM\]](https://developers.openai.com/api/docs/guides/custom-mcp-server)
- ผู้ใช้เลือกให้จำการ approve หรือ deny ของ tool หนึ่งไว้ตลอดบทสนทนาได้ ถ้าเปิดบทสนทนาใหม่หรือ refresh ChatGPT จะถามใหม่ [\[OAI-CUSTOM\]](https://developers.openai.com/api/docs/guides/custom-mcp-server)
- ChatGPT อาจถามยืนยันตาม app permissions, บริบท และระดับผลกระทบของ action และ action ที่เสี่ยงมากบางอย่างอาจถูกบล็อกแทนที่จะถาม [\[OAI-HELP\]](https://help.openai.com/en/articles/12584461-connecting-custom-mcp-servers-in-chatgpt) Workspace Agents ใช้การตั้งค่าแยกของแต่ละ agent [\[OAI-HELP\]](https://help.openai.com/en/articles/12584461-connecting-custom-mcp-servers-in-chatgpt) admin ของ Enterprise/Edu เปิดหรือปิด tool รายตัวได้ [\[OAI-HELP\]](https://help.openai.com/en/articles/12584461-connecting-custom-mcp-servers-in-chatgpt)
- **UNVERIFIED**: ยังไม่พบเอกสารที่บอกว่า `destructiveHint` หรือ `idempotentHint` เปลี่ยนพฤติกรรมการยืนยันของ ChatGPT อย่างไร เอกสารที่พบพูดถึงเฉพาะ `readOnlyHint` [\[OAI-CUSTOM\]](https://developers.openai.com/api/docs/guides/custom-mcp-server) และพูดกว้าง ๆ ว่า annotation ช่วยให้ ChatGPT เลือกพฤติกรรมการยืนยันได้ [\[OAI-MCP\]](https://developers.openai.com/plugins/build/mcp-server) ต้องทดสอบจริง

### 5.4 Tool ที่ต้องมี

- `search`/`fetch` **ไม่บังคับ** อีกต่อไป [\[OAI-HELP\]](https://help.openai.com/en/articles/12584461-connecting-custom-mcp-servers-in-chatgpt) [\[OAI-CUSTOM\]](https://developers.openai.com/api/docs/guides/custom-mcp-server)
- แต่ถ้าจะให้ทำงานกับ **company knowledge** หรือ **deep research** ต้องมี `search` (รับ query string คืน `{results:[{id,title,url}]}`) และ `fetch` (รับ id คืน `{id,title,text,url,metadata}`) ตาม schema ของ OpenAI [\[OAI-APIMCP\]](https://developers.openai.com/api/docs/mcp) [\[OAI-MCP\]](https://developers.openai.com/plugins/build/mcp-server) deep research ใช้ได้เฉพาะ read/fetch ใช้ write ไม่ได้ [\[OAI-HELP\]](https://help.openai.com/en/articles/12584461-connecting-custom-mcp-servers-in-chatgpt)
- ถ้าต้องการรองรับหลายบัญชี ให้มี profile tool แบบอ่านอย่างเดียวที่ทำเครื่องหมาย `_meta["openai/profile"]: true` และคืน `id` ที่เป็น opaque และคงที่ [\[OAI-AUTH\]](https://developers.openai.com/plugins/build/auth) (ไม่บังคับ)
- server `instructions`: เนื้อหาสำคัญควรอยู่ใน 512 ตัวอักษรแรก [\[OAI-CUSTOM\]](https://developers.openai.com/api/docs/guides/custom-mcp-server) [\[OAI-MCP\]](https://developers.openai.com/plugins/build/mcp-server)

### 5.5 แผนที่ใช้งานได้

- Help Center: "Custom MCP server connections and full MCP support are available for ChatGPT Business and Enterprise/Edu customers on ChatGPT web" ใช้บนมือถือไม่ได้ [\[OAI-HELP\]](https://help.openai.com/en/articles/12584461-connecting-custom-mcp-servers-in-chatgpt) ใน Business เฉพาะ admin/owner ที่สร้างและ publish ได้ ใน Enterprise/Edu admin ให้สิทธิ์สมาชิกผ่าน RBAC ได้ [\[OAI-HELP\]](https://help.openai.com/en/articles/12584461-connecting-custom-mcp-servers-in-chatgpt)
- Plugin directory มีให้ทุกแผน แต่การติดตั้งหรือใช้ plugin แต่ละตัวขึ้นกับแผน, workspace, role และภูมิภาค [\[OAI-PLUGINS\]](https://help.openai.com/en/articles/20001256-plugins-in-chatgpt) Quickstart ของ OpenAI สร้าง "personal plugin" จาก custom MCP server [\[OAI-QS\]](https://developers.openai.com/plugins/quickstart)
- **UNVERIFIED**: ผู้ใช้ Plus/Pro/Go/Free เพิ่ม custom MCP server ที่มี write action ได้หรือไม่ เอกสารทางการไม่ได้ระบุชัด ต้องลองกับบัญชี Plus/Pro จริง หรือตรวจ Help Center อีกครั้งก่อนตัดสินใจ
- เมื่อแก้ tool definition: ถ้าใช้ "Use dynamic tools" (ค่าเริ่มต้นของ workspace plugin ใหม่) แต่ละการเชื่อมต่อจะค้นหา tool เอง ถ้าไม่ใช้ ChatGPT จะใช้ snapshot ร่วม และถ้าแก้แบบไม่เข้ากันย้อนหลัง tool call อาจ error จนกว่า admin จะ refresh [\[OAI-HELP\]](https://help.openai.com/en/articles/12584461-connecting-custom-mcp-servers-in-chatgpt) [\[OAI-CUSTOM\]](https://developers.openai.com/api/docs/guides/custom-mcp-server) OpenAI แนะนำให้ชื่อและ schema ของ tool เข้ากันได้ย้อนหลังเสมอ [\[OAI-MCP\]](https://developers.openai.com/plugins/build/mcp-server)

## 5A. Claude remote MCP connectors (เทียบกับ ChatGPT)

- ใช้ได้บน Free, Pro, Max, Ultra, Team และ Enterprise (Free ได้ 1 custom connector) [\[CL-HELP\]](https://support.claude.com/en/articles/11175166-get-started-with-custom-connectors-using-remote-mcp) Claude เชื่อมต่อจาก cloud ของ Anthropic ไม่ใช่จากเครื่องผู้ใช้ server จึงต้องเข้าถึงได้จาก IP ของ Anthropic และต้องใช้พอร์ต 443 ใส่พอร์ตอื่นใน URL ไม่ได้ [\[CL-HELP\]](https://support.claude.com/en/articles/11175166-get-started-with-custom-connectors-using-remote-mcp)
- Transport: Streamable HTTP เป็นหลัก ยังรองรับ HTTP+SSE แบบเก่า [\[CL-BUILD\]](https://claude.com/docs/connectors/building)
- Auth: OAuth (CIMD / DCR / ใช้ OAuth client ของเราเอง), API key หรือ static header (บน custom connector) และไม่ใช้ auth [\[CL-HELP\]](https://support.claude.com/en/articles/11175166-get-started-with-custom-connectors-using-remote-mcp) [\[CL-AUTH\]](https://claude.com/docs/connectors/building/authentication) ไม่รองรับ `client_credentials` [\[CL-AUTH\]](https://claude.com/docs/connectors/building/authentication)
- รายละเอียดที่ Claude เข้มกว่าสเปก [\[CL-AUTH\]](https://claude.com/docs/connectors/building/authentication): ต้องตอบ `401` จึงจะเริ่ม sign-in (Claude ไม่สนใจ `WWW-Authenticate` ใน `200`), ใช้ entry แรกของ `authorization_servers` เท่านั้น, CIMD ต้องการทั้ง `client_id_metadata_document_supported: true` และ `none` ใน `token_endpoint_auth_methods_supported` ไม่อย่างนั้นจะ fallback ไป DCR, redirect คือ `https://claude.ai/api/mcp/auth_callback` และ loopback ที่ไม่ผูกพอร์ตสำหรับ Claude Code, discovery/registration/token endpoint ต้องตอบภายใน 10 วินาที (refresh ภายใน 30 วินาที), `/token` ต้องรับ `application/x-www-form-urlencoded` และต้องคืน `invalid_grant` เมื่อ refresh token ใช้ไม่ได้
- Step-up: ตอบ `403` + `error="insufficient_scope"` + `scope` จาก gate ระดับ HTTP แล้ว Claude จะให้ผู้ใช้ re-authorize และเรียกซ้ำ [\[CL-LAZY\]](https://claude.com/docs/connectors/building/lazy-authentication) Claude cache metadata ราว 5 นาที [\[CL-LAZY\]](https://claude.com/docs/connectors/building/lazy-authentication)
- Claude ยังไม่รองรับ resource subscriptions และ sampling [\[CL-BUILD\]](https://claude.com/docs/connectors/building)

## 6. การเลือก Go library และโครง server ขั้นต่ำ

### 6.1 ข้อแนะนำ: ใช้ official Go SDK

| เกณฑ์ | `github.com/modelcontextprotocol/go-sdk` |
| - | - |
| เวอร์ชันล่าสุด | **v1.9.1** (2026-12-07) แก้ regression ของ v1.9.0 ที่ argument จำนวนเต็มซึ่งเขียนเป็น `3.0` หรือ `1e2` unmarshal เข้า `int` ไม่ได้ [\[GOREL\]](https://github.com/modelcontextprotocol/go-sdk/releases) ถัดลงไปคือ v1.9.0 (2026-11-30) และ v1.8.0 (2026-09-14) [\[GOREL\]](https://github.com/modelcontextprotocol/go-sdk/releases) |
| Protocol | v1.7.0 ขึ้นไปรองรับ `2026-07-28`, `2025-11-25`, `2025-06-18`, `2025-03-26`, `2024-11-05` และ v1.9.x ยังใช้ `2026-07-28` เป็นเวอร์ชันใหม่สุด [\[GOREADME\]](https://github.com/modelcontextprotocol/go-sdk/blob/main/README.md) [\[GOREL\]](https://github.com/modelcontextprotocol/go-sdk/releases) |
| Go toolchain | `go.mod` ของ SDK ต้องการ `go 1.26.0` [\[GOMOD\]](https://github.com/modelcontextprotocol/go-sdk/blob/main/go.mod) ส่วน repo ของเราใช้ `go 1.27.3` จึงใช้ได้ |
| Transport | `mcp.NewStreamableHTTPHandler` (เป็น `http.Handler`) มี `Stateless`, `JSONResponse`, `MaxRequestBodyBytes`, `StreamKeepAlive`, `PropagateRequestCancellation` และ `OnRequestSummary` [\[GOSTREAM\]](https://github.com/modelcontextprotocol/go-sdk/blob/main/mcp/streamable.go) |
| Auth | `auth.RequireBearerToken(verifier, opts)` เป็น middleware ที่ตรวจ expiry และ scope แล้วใส่ `WWW-Authenticate` ให้ `auth.ProtectedResourceMetadataHandler` เสิร์ฟ RFC 9728 พร้อม CORS `*` และ `TokenInfo` เข้าถึงได้ผ่าน `req.Extra.TokenInfo` หรือ `auth.TokenInfoFromContext` [\[GOPROTO\]](https://github.com/modelcontextprotocol/go-sdk/blob/main/docs/protocol.md) [\[GOAUTH\]](https://github.com/modelcontextprotocol/go-sdk/blob/main/auth/auth.go) |
| Typed tools | `mcp.AddTool[In, Out]` สร้าง schema จาก struct และ tag `jsonschema:"…"` และ validate ทั้ง input/output [\[GOSRV\]](https://github.com/modelcontextprotocol/go-sdk/blob/main/docs/server.md) |
| อื่น ๆ | `AddReceivingMiddleware` สำหรับ audit และ metrics [\[GOSRV-SRC\]](https://github.com/modelcontextprotocol/go-sdk/blob/main/mcp/server.go), `SchemaCache` สำหรับกรณีสร้าง server ใหม่ทุก request [\[GOSRV\]](https://github.com/modelcontextprotocol/go-sdk/blob/main/docs/server.md), flag `MCPGODEBUG` สำหรับย้อนพฤติกรรมบางอย่าง (flag ชุดใหม่ใน v1.9.0 จะถูกถอดใน v1.11.0) [\[GOREL\]](https://github.com/modelcontextprotocol/go-sdk/releases) |

- เหตุผล: เป็น SDK ทางการ รองรับ revision ล่าสุดและแบบ dual-era มี helper สำหรับ OAuth resource server ครบ และตัวอย่าง Go ในเอกสาร Plugins ของ OpenAI ก็ใช้ SDK นี้ (pin v1.8.0) [\[OAI-MCP\]](https://developers.openai.com/plugins/build/mcp-server)
- ทางเลือก: README ของ SDK ทางการระบุว่า `mark3labs/mcp-go` ยังเป็น "viable alternative" [\[GOREADME\]](https://github.com/modelcontextprotocol/go-sdk/blob/main/README.md) **UNVERIFIED**: ตรวจไม่ได้ว่า mcp-go รองรับ `2026-07-28` (stateless/MRTR/`server/discover`) แล้วหรือยัง ต้องดู release notes ของ mcp-go ถ้าจะพิจารณา
- **(ข้อเสนอ)** pin `github.com/modelcontextprotocol/go-sdk v1.9.1` ใน `go.mod`, ติดตาม release notes ทุกครั้ง และเขียน integration test ที่ยิง HTTP จริงทั้งแบบ modern และ legacy

### 6.2 Endpoint ที่ต้องมี

| Path | หน้าที่ |
| - | - |
| `POST /mcp` | MCP endpoint (Streamable HTTP, stateless) [\[SHTTP\]](https://modelcontextprotocol.io/specification/2026-07-28/basic/transports/streamable-http) |
| `GET /.well-known/oauth-protected-resource/mcp` และ `GET /.well-known/oauth-protected-resource` | Protected Resource Metadata ทั้งแบบแทรก path และแบบ root [\[ASD\]](https://modelcontextprotocol.io/specification/2026-07-28/basic/authorization/authorization-server-discovery) |
| AS (แยก host หรือ host เดียวกันก็ได้) | `/.well-known/oauth-authorization-server` หรือ `/.well-known/openid-configuration`, `/authorize`, `/token`, JWKS, หน้า consent และ `/register` ถ้าเปิด DCR [\[AUTH\]](https://modelcontextprotocol.io/specification/2026-07-28/basic/authorization) [\[OAI-AUTH\]](https://developers.openai.com/plugins/build/auth) |

### 6.3 โครงโค้ด (โครงร่าง ไม่ใช่โค้ดเต็ม)

```go
// cmd/api: ลำดับ middleware คือ Origin check → RequireBearerToken → scope gate → MCP handler
srv := mcp.NewServer(&mcp.Implementation{Name: "dream-social", Version: buildVersion}, &mcp.ServerOptions{
    Instructions: "Dream Social: จัดการโพสต์โซเชียล ... (ข้อความสำคัญอยู่ใน 512 ตัวแรก)",
    PageSize:     50,
    // SupportedProtocolVersions: จำกัดหลังจากเก็บ log เวอร์ชันจริงแล้ว (หัวข้อ 2.4)
})
registerTools(srv, deps) // เรียก mcp.AddTool ทีละ tool ดูหัวข้อ 8
srv.AddReceivingMiddleware(auditMiddleware(deps.Audit)) // บันทึกทุก method ที่ dispatch

mcpHandler := mcp.NewStreamableHTTPHandler(
    func(*http.Request) *mcp.Server { return srv },
    &mcp.StreamableHTTPOptions{
        Stateless:           true, // จำเป็นสำหรับ 2026-07-28
        JSONResponse:        true, // งานยาวให้ทำผ่าน background job แล้วคืนสถานะทันที
        MaxRequestBodyBytes: 1 << 20,
        Logger:              logger,
    })

verifier := func(ctx context.Context, raw string, r *http.Request) (*auth.TokenInfo, error) {
    // ตรวจ signature ผ่าน JWKS, iss == issuer ของเรา, aud == "https://<host>/mcp" (RFC 8707),
    // exp/nbf แล้วแปลง scope และตั้ง UserID = sub (ใช้ผูก session ของ client legacy)
    // ถ้าล้มเหลว คืน auth.ErrInvalidToken (401) หรือ auth.ErrForbidden (403 ไม่มี step-up)
}
protected := auth.RequireBearerToken(verifier, &auth.RequireBearerTokenOptions{
    ResourceMetadataURL: "https://<host>/.well-known/oauth-protected-resource/mcp",
    // ไม่ใส่ Scopes ที่นี่ เพราะ scope ต่าง tool ต่างกัน ให้ scopeGate ตัดสินแทน
})(scopeGate(toolScopes, mcpHandler))

mux.Handle("POST /mcp", originCheck(allowedOrigins, protected))
prm := &oauthex.ProtectedResourceMetadata{
    Resource:             "https://<host>/mcp",
    AuthorizationServers: []string{"https://<issuer>"}, // ใช้ issuer identifier ตัวเดียว (Claude ใช้แค่ entry แรก)
    ScopesSupported:      []string{"social:read", "social:draft"},
}
mux.Handle("GET /.well-known/oauth-protected-resource/mcp", auth.ProtectedResourceMetadataHandler(prm))
mux.Handle("GET /.well-known/oauth-protected-resource", auth.ProtectedResourceMetadataHandler(prm))
```

ที่มาของชื่อ API ในโครงนี้: [\[GOPROTO\]](https://github.com/modelcontextprotocol/go-sdk/blob/main/docs/protocol.md) [\[GOSRV\]](https://github.com/modelcontextprotocol/go-sdk/blob/main/docs/server.md) [\[GOSTREAM\]](https://github.com/modelcontextprotocol/go-sdk/blob/main/mcp/streamable.go) [\[GOAUTH\]](https://github.com/modelcontextprotocol/go-sdk/blob/main/auth/auth.go) [\[GOSRV-SRC\]](https://github.com/modelcontextprotocol/go-sdk/blob/main/mcp/server.go) ส่วน `scopeGate`, `originCheck`, `auditMiddleware`, `registerTools` เป็นโค้ดที่เราต้องเขียนเอง **(ข้อเสนอ)** ลักษณะของ `scopeGate` อธิบายในหัวข้อ 8.2

```go
// รูปแบบของ tool หนึ่งตัว (โครงร่าง)
type SchedulePostIn struct {
    WorkspaceID    string `json:"workspace_id" jsonschema:"workspace ที่ผู้ใช้เป็นสมาชิก"`
    BrandID        string `json:"brand_id"`
    PostID         string `json:"post_id"`
    ScheduledAt    string `json:"scheduled_at" jsonschema:"RFC 3339 พร้อม offset เช่น 2026-12-22T09:00:00+07:00"`
    IdempotencyKey string `json:"idempotency_key" jsonschema:"UUID ที่ client สร้าง ใช้ค่าเดิมเมื่อ retry"`
    DryRun         bool   `json:"dry_run,omitempty" jsonschema:"true = ตรวจและคืนผลที่จะเกิดขึ้นโดยไม่เปลี่ยนข้อมูล"`
}
type SchedulePostOut struct {
    PostID      string `json:"post_id"`
    Status      string `json:"status"` // เช่น SCHEDULED
    ScheduledAt string `json:"scheduled_at"`
    DryRun      bool   `json:"dry_run"`
    Replayed    bool   `json:"idempotent_replay"`
    AuditID     string `json:"audit_id"`
}
func ptr[T any](v T) *T { return &v }

mcp.AddTool(srv, &mcp.Tool{
    Name:        "schedule_post",
    Title:       "Schedule post",
    Description: "Use this when the user wants to schedule an approved post ...",
    Annotations: &mcp.ToolAnnotations{ReadOnlyHint: false, DestructiveHint: ptr(false),
        IdempotentHint: true, OpenWorldHint: ptr(false)},
    Meta: mcp.Meta{"securitySchemes": []map[string]any{
        {"type": "oauth2", "scopes": []string{"social:schedule"}}}},
}, func(ctx context.Context, req *mcp.CallToolRequest, in SchedulePostIn) (*mcp.CallToolResult, SchedulePostOut, error) {
    ti := req.Extra.TokenInfo // ตรวจแล้วโดย RequireBearerToken
    // 1) ตรวจ scope อีกชั้น (defense in depth) 2) RBAC + brand isolation จาก ti.UserID
    // 3) idempotency 4) ถ้า dry_run: validate แล้ว return 5) ทำงาน + เขียน audit ใน transaction เดียวกัน
    // error ทาง business (เช่น เวลาอยู่ในอดีต) ให้ return err ปกติ SDK จะแปลงเป็น isError=true
})
```

`Meta` (`securitySchemes`) และ annotations ตามตัวอย่าง Go ของ OpenAI [\[OAI-AUTH\]](https://developers.openai.com/plugins/build/auth) ส่วนชนิดของ field มาจาก [\[GOTYPES\]](https://github.com/modelcontextprotocol/go-sdk/blob/main/mcp/protocol.go) ข้อควรระวัง: ต้องตรวจ schema ที่ SDK infer ได้ (เช่น ฟิลด์ใดเป็น `required`) ด้วย `jsonschema.For` และปรับเองถ้าจำเป็น ตามตัวอย่างใน [\[GOSRV\]](https://github.com/modelcontextprotocol/go-sdk/blob/main/docs/server.md)

## 7. Security guidance

### 7.1 Confused deputy

- ช่องโหว่นี้เกิดกับ **MCP proxy server** ที่ใช้ static client ID กับ AS ของบุคคลที่สาม และเปิดให้ client ลงทะเบียนแบบ dynamic เมื่อ AS ภายนอกตั้ง consent cookie ไว้แล้ว แต่ proxy ไม่มี consent แยกตาม client ผู้โจมตีจะได้ authorization code ไปโดยที่ผู้ใช้ไม่ได้ยินยอม [\[BP\]](https://modelcontextprotocol.io/docs/2026-07-28/tutorials/security/security_best_practices)
- ข้อบังคับ: proxy ต้องเก็บรายการ `client_id` ที่ผู้ใช้อนุมัติแล้ว และต้องตรวจรายการนี้ก่อนส่งต่อไป AS ภายนอก หน้า consent ต้องแสดงชื่อ client, scope และ `redirect_uri` ต้องมี CSRF protection และ `frame-ancestors` หรือ `X-Frame-Options: DENY` cookie ต้องมี prefix `__Host-` และตั้ง `Secure`, `HttpOnly`, `SameSite=Lax` redirect URI ต้องตรงทุกตัวอักษร และ `state` ต้องสุ่ม ใช้ได้ครั้งเดียว และอายุสั้น [\[BP\]](https://modelcontextprotocol.io/docs/2026-07-28/tutorials/security/security_best_practices) [\[ASEC\]](https://modelcontextprotocol.io/specification/2026-07-28/basic/authorization/security-considerations)
- กรณีของ Dream Social **(ข้อเสนอ)**: ถ้า AS ของเราให้ login ผ่าน IdP ภายนอก (เช่น Google) หรือเปิด DCR ต้องทำ consent ตาม client ข้างต้น ส่วนการเชื่อม Facebook/Instagram ฯลฯ ให้ทำผ่าน dashboard แยกจาก OAuth flow ของ MCP และห้ามให้ MCP flow เป็นทางลัดไปขอ consent ของแพลตฟอร์มโซเชียล

### 7.2 ห้าม token passthrough

- MCP server **ห้าม**รับ token ที่ไม่ได้ออกมาให้ตัวเอง และ**ห้าม**ส่ง token ที่รับจาก MCP client ต่อไปยัง API ปลายทาง ถ้าต้องเรียก upstream ให้ใช้ token อีกตัวที่ upstream AS ออกให้ [\[ASEC\]](https://modelcontextprotocol.io/specification/2026-07-28/basic/authorization/security-considerations) [\[BP\]](https://modelcontextprotocol.io/docs/2026-07-28/tutorials/security/security_best_practices)
- สำหรับเรา **(ข้อเสนอ)**: token ของ ChatGPT หรือ Claude ใช้ได้กับ `https://<host>/mcp` เท่านั้น เวลาโพสต์ไปยังแพลตฟอร์มโซเชียล Publishing Engine ใช้ platform token ของ social account ที่เข้ารหัสเก็บไว้แยก และ MCP token ห้ามถูกส่งออกนอกระบบไม่ว่าทางใด
- Go SDK ไม่ตรวจ audience ให้ การตรวจนี้เป็นหน้าที่ของ `TokenVerifier` ที่เราเขียน [\[GOPROTO\]](https://github.com/modelcontextprotocol/go-sdk/blob/main/docs/protocol.md)

### 7.3 Session hijacking และ state handle hijacking

- `2026-07-28`: ไม่มี protocol session แล้ว ความเสี่ยงย้ายไปอยู่ที่ state handle (ID ที่ server ออกให้แล้วส่งกลับมาเป็น argument) ข้อบังคับ: ต้องตรวจทุก request และการถือ handle ไม่นับเป็นการยืนยันตัวตน handle ควรสุ่มแบบคาดเดาไม่ได้และมีวันหมดอายุ และควรผูกกับ user ฝั่ง server เช่นเก็บเป็นคีย์ `<user_id>:<handle>` โดย `user_id` ต้องมาจาก token ที่ตรวจแล้ว [\[BP\]](https://modelcontextprotocol.io/docs/2026-07-28/tutorials/security/security_best_practices) [\[TOOLS\]](https://modelcontextprotocol.io/specification/2026-07-28/server/tools)
- `2025-11-25` (client legacy): ห้ามใช้ session แทนการยืนยันตัวตน session ID ต้องสุ่มแบบปลอดภัยและผูกกับ user [\[BP25\]](https://modelcontextprotocol.io/docs/2025-11-25/tutorials/security/security_best_practices#session-hijacking) Go SDK ทำให้แล้ว: ถ้า `TokenVerifier` ตั้ง `TokenInfo.UserID` transport จะผูก session กับ user และตอบ `403` เมื่อ user ไม่ตรง [\[GOPROTO\]](https://github.com/modelcontextprotocol/go-sdk/blob/main/docs/protocol.md) ดังนั้นต้องตั้ง `UserID = sub` เสมอ
- สำหรับเรา **(ข้อเสนอ)**: ID ที่ tool คืนให้ (`post_id`, `media_id`, `preview_id`, `confirmation_token`, cursor) ต้องตรวจ ownership และ brand ทุกครั้ง ส่วน handle ชั่วคราวให้มีอายุจำกัด

### 7.4 เรื่องอื่นที่เกี่ยวข้อง

- server **ต้อง** validate input ทุกตัว ต้องมี access control ต้อง rate limit การเรียก tool และต้อง sanitize output [\[TOOLS\]](https://modelcontextprotocol.io/specification/2026-07-28/server/tools)
- Prompt injection: OpenAI และ Anthropic เตือนว่า server ที่ไม่น่าเชื่อถืออาจหลอกให้ model เรียก tool ในทางที่ไม่ตั้งใจ [\[OAI-CUSTOM\]](https://developers.openai.com/api/docs/guides/custom-mcp-server) [\[CL-HELP\]](https://support.claude.com/en/articles/11175166-get-started-with-custom-connectors-using-remote-mcp) **(ข้อเสนอ)** เนื้อหาที่ดึงมาจากภายนอก (`import_article`, ความเห็นในโพสต์) ให้คืนในฟิลด์ข้อมูลที่ระบุชัด และอย่าเขียน description ของ tool ในรูปคำสั่งถึง model ซึ่งเป็นเกณฑ์ของ Claude ด้วย [\[CL-REVIEW\]](https://claude.com/docs/connectors/building/review-criteria)
- SSRF: หัวข้อ SSRF ในสเปกพูดถึงฝั่ง client เป็นหลัก [\[BP\]](https://modelcontextprotocol.io/docs/2026-07-28/tutorials/security/security_best_practices) **(ข้อเสนอ)** ใช้มาตรการเดียวกัน (บล็อก private IP และ link-local รวมถึง `169.254.169.254`, ตรวจ redirect, ใช้ egress proxy) กับ tool ที่ไปดึง URL ภายนอก เช่น `import_article` และ `upload_media` ที่รับ URL
- Logging: ห้ามมี access token หรือข้อมูลอ่อนไหวที่ไม่จำเป็นใน log [\[OAI-MCP\]](https://developers.openai.com/plugins/build/mcp-server)

## 8. ข้อเสนอการออกแบบสำหรับ tool ของ Dream Social

> ทั้งหัวข้อนี้เป็น **(ข้อเสนอ)** ที่ออกแบบบนข้อเท็จจริงในหัวข้อ 1-7 รายการ tool มาจาก MASTER_PROMPT หัวข้อ 10 [\[MP\]](../requirements/MASTER_PROMPT.md)

### 8.1 Permission scopes และการจับคู่กับ tool

MASTER_PROMPT กำหนดให้แยก permission เป็น Read, Draft, Schedule, Approve, Publish และ Delete [\[MP\]](../requirements/MASTER_PROMPT.md) จึงเสนอ OAuth scopes แบบนี้:

| Scope | ใช้กับ tool | `readOnlyHint` | `destructiveHint` | `idempotentHint` | `openWorldHint` |
| - | - | - | - | - | - |
| `social:read` | `list_workspaces`, `list_brands`, `get_brand`, `list_social_accounts`, `get_account_status`, `list_posts`, `get_post`, `preview_post`, `get_calendar`, `get_queue`, `get_available_slots`, `get_next_available_slot`, `list_media`, `get_media`, `validate_media`, `list_pending_approvals`, analytics ทุกตัว, `list_automations` (และ `search`/`fetch` ถ้าจะรองรับ company knowledge) | `true` | - | - | `false` |
| `social:draft` | `create_draft`, `update_draft`, `duplicate_post`, `upload_media`, `submit_for_approval`, `generate_social_posts`, `import_article`, `create_automation`, `update_automation` | `false` | `false` (ถ้าเก็บ revision ของ draft ไว้ให้ย้อนได้) | `true` (เมื่อใช้ `idempotency_key`) | `false` ยกเว้น `import_article` และ `upload_media` แบบรับ URL เป็น `true` |
| `social:schedule` | `schedule_post`, `reschedule_post`, `cancel_post`, `pause_queue`, `resume_queue`, `pause_automation` | `false` | `false` (ทุกตัวย้อนกลับได้) | `true` | `false` |
| `social:approve` | `approve_post`, `reject_post`, `request_changes` | `false` | `false` | `true` | `false` |
| `social:publish` | `publish_post`, `retry_failed_post` | `false` | **`true`** (โพสต์สาธารณะดึงกลับไม่ได้ ตามเกณฑ์ OpenAI [\[OAI-REVIEW\]](https://developers.openai.com/plugins/deploy/app-review)) | `true` | **`true`** (เผยแพร่ไปยังแพลตฟอร์มภายนอก) |
| `social:delete` | `delete_post`, `delete_media` (MASTER_PROMPT แยก permission Delete ไว้ แต่ยังไม่มีชื่อ tool [\[MP\]](../requirements/MASTER_PROMPT.md)) | `false` | **`true`** | `true` | `false` (ถ้าลบจากแพลตฟอร์มโซเชียลด้วยให้เป็น `true`) |

หลักการ:

- **Scope เป็นเพดานสิทธิ์ ไม่ใช่ตัวให้สิทธิ์**: สิทธิ์ที่ใช้ได้จริง = scope ใน token ∩ role ของผู้ใช้ใน workspace (RBAC) ∩ brand ที่ผู้ใช้เข้าถึงได้ การดู scope ใน token อย่างเดียวโดยไม่มี authorization ฝั่ง server เป็นข้อผิดพลาดที่ MCP เตือนไว้ [\[BP\]](https://modelcontextprotocol.io/docs/2026-07-28/tutorials/security/security_best_practices) ทุก tool ต้องรับ `workspace_id` และ `brand_id` ที่ชัดเจน แล้วตรวจกับ `sub` ใน token (brand isolation ตาม [\[MP\]](../requirements/MASTER_PROMPT.md))
- scope ไม่ซ้อนกัน (ไม่มี hierarchy) จึงไม่ต้องจัดการ scope hierarchy ตาม [\[AUTH\]](https://modelcontextprotocol.io/specification/2026-07-28/basic/authorization) ห้ามใช้ scope ครอบจักรวาลอย่าง `social:*` หรือ `admin` [\[BP\]](https://modelcontextprotocol.io/docs/2026-07-28/tutorials/security/security_best_practices)
- **Least privilege**: ใน PRM ให้ `scopes_supported` = `["social:read", "social:draft"]` และ `scope` ใน `401` เป็นค่าเดียวกัน scope ที่เหลือขอผ่าน step-up `403 insufficient_scope` เมื่อมีการเรียก tool ที่ต้องใช้ [\[AUTH\]](https://modelcontextprotocol.io/specification/2026-07-28/basic/authorization) [\[BP\]](https://modelcontextprotocol.io/docs/2026-07-28/tutorials/security/security_best_practices) ที่ AS metadata ให้ประกาศ scope ทั้ง 6 ตัว + `offline_access` (+ `openid email` ถ้าต้องการรองรับ workspace domain restriction ของ ChatGPT Enterprise [\[OAI-AUTH\]](https://developers.openai.com/plugins/build/auth))
- ใส่ `_meta.securitySchemes = [{type:"oauth2", scopes:[<scope ของ tool>]}]` ในทุก tool เพื่อให้ ChatGPT แสดงหน้า consent ได้ถูกต้อง [\[OAI-AUTH\]](https://developers.openai.com/plugins/build/auth)
- **ไม่กรอง `tools/list` ตาม scope** แม้สเปกจะอนุญาต [\[TOOLS\]](https://modelcontextprotocol.io/specification/2026-07-28/server/tools) เพราะถ้าผู้ใช้มองไม่เห็น tool ก็จะไม่เกิด step-up และ ChatGPT แบบ snapshot ก็ไม่ชอบ tool list ที่เปลี่ยนไปมา [\[OAI-HELP\]](https://help.openai.com/en/articles/12584461-connecting-custom-mcp-servers-in-chatgpt) ให้ตรวจสิทธิ์ตอนเรียก tool แทน
- API key ที่ระบบมีอยู่ (`internal/store/apikeys.sql.go`) ใช้กับ ChatGPT ไม่ได้ [\[OAI-AUTH\]](https://developers.openai.com/plugins/build/auth) กับ Claude ใช้ได้ในรูป `static_headers` แต่ทุกคนใน org ใช้ key เดียวกัน จึงห้ามใช้ key ระบุตัวผู้ใช้ [\[CL-AUTH\]](https://claude.com/docs/connectors/building/authentication) ให้จำกัดการใช้ API key ไว้ที่ agent ภายในและงานอัตโนมัติ และบันทึก `actor_type` แยกจาก OAuth

### 8.2 จุดบังคับสิทธิ์และรูปแบบ error

1. **HTTP middleware (ก่อนถึง SDK)**: ไม่มี token หรือ token ไม่ถูกต้อง ตอบ `401` + `WWW-Authenticate: Bearer resource_metadata="…", scope="social:read social:draft"` [\[AUTH\]](https://modelcontextprotocol.io/specification/2026-07-28/basic/authorization) [\[CL-AUTH\]](https://claude.com/docs/connectors/building/authentication)
2. **`scopeGate`**: parse JSON-RPC body เองแล้วคืน body ให้ SDK อ่านต่อ ห้ามเชื่อ header `Mcp-Name` อย่างเดียว เพราะ middleware นี้ทำงานก่อนที่ SDK จะตรวจว่า header ตรงกับ body และสำหรับ revision ก่อน `2026-07-28` SDK ไม่รู้จัก `Mcp-Method`/`Mcp-Name` [\[GOPROTO\]](https://github.com/modelcontextprotocol/go-sdk/blob/main/docs/protocol.md) [\[SHTTP\]](https://modelcontextprotocol.io/specification/2026-07-28/basic/transports/streamable-http) ถ้า body เป็น batch ให้ตรวจทุก message ตามแบบตัวอย่างของ Claude [\[CL-LAZY\]](https://claude.com/docs/connectors/building/lazy-authentication) ถ้าเป็น `tools/call` ที่ต้องใช้ scope ที่ token ไม่มี ตอบ `403` + `error="insufficient_scope", scope="<scope ที่มีอยู่แล้ว + scope ที่ต้องการ>", resource_metadata="…"` ใน challenge เดียว [\[AUTH\]](https://modelcontextprotocol.io/specification/2026-07-28/basic/authorization) Claude ต้องการให้ตอบที่ระดับ HTTP แบบนี้และให้ใส่ scope ที่มีอยู่แล้วด้วย [\[CL-LAZY\]](https://claude.com/docs/connectors/building/lazy-authentication)
3. **ใน tool handler**: ตรวจ scope ซ้ำอีกชั้น (เผื่อ middleware ถูกตั้งค่าผิด) แล้วตรวจ RBAC และ brand ถ้าไม่มีสิทธิ์ในระดับ business (เช่น เป็นผู้ใช้ role Editor ที่สั่ง approve) ให้คืน tool execution error (`isError: true`) ที่อธิบายเหตุผล ไม่ใช่ `403` เพราะ re-auth ไม่ได้ช่วยอะไร (เหตุผลเดียวกับ `ErrForbidden` ใน Go SDK [\[GOAUTH\]](https://github.com/modelcontextprotocol/go-sdk/blob/main/auth/auth.go))
4. **UNVERIFIED (ChatGPT)**: ChatGPT ทำ step-up เมื่อได้ HTTP `403 insufficient_scope` หรือไม่ ยังไม่ชัด เอกสารที่พบบอกเพียงว่า ChatGPT ทำ reauthorization เพื่อขอ scope เพิ่มได้ และแสดง UI เชื่อมบัญชีระดับ tool เมื่อ tool result มี `_meta["mcp/www_authenticate"]` [\[OAI-AUTH\]](https://developers.openai.com/plugins/build/auth) ต้องทดสอบ ถ้าไม่ได้ ทางเลือกคือ (ก) ให้ `scopeGate` คืนเป็น tool result `isError` + `_meta["mcp/www_authenticate"]` เมื่อ client เป็น ChatGPT (ดูจาก `clientInfo` ใน `_meta` ซึ่งเป็นแค่ SHOULD [\[CL\]](https://modelcontextprotocol.io/specification/2026-07-28/changelog) หรือจาก `client_id` ใน token) หรือ (ข) ขอ scope ทั้ง 6 ตั้งแต่แรก แล้วให้หน้า consent ของ AS ให้ผู้ใช้เลือกเอง (AS ออก scope เพียงบางส่วนได้ [\[BP\]](https://modelcontextprotocol.io/docs/2026-07-28/tutorials/security/security_best_practices))

### 8.3 `idempotency_key`

- เหตุผลที่ต้องมี: (1) ใน `2026-07-28` ถ้า stream ขาด client ต้องส่ง request ใหม่ด้วย request ID ใหม่ [\[CL\]](https://modelcontextprotocol.io/specification/2026-07-28/changelog) จึงใช้ JSON-RPC id กันซ้ำไม่ได้ (2) ระบบไม่มี protocol session ให้ผูก state [\[CL\]](https://modelcontextprotocol.io/specification/2026-07-28/changelog) (3) ChatGPT อาจถามยืนยันซ้ำ และ model อาจเรียกซ้ำเอง [\[OAI-CUSTOM\]](https://developers.openai.com/api/docs/guides/custom-mcp-server) (4) MASTER_PROMPT กำหนดให้คำสั่งที่เปลี่ยนข้อมูลต้อง idempotent และมีตาราง `idempotency_keys` [\[MP\]](../requirements/MASTER_PROMPT.md)
- รูปแบบ: ทุก tool ใน `social:draft` ขึ้นไปมี argument `idempotency_key` (string, UUID, **required** สำหรับ schedule/approve/publish/delete) description ต้องบอก model ว่า "สร้าง UUID ใหม่สำหรับแต่ละเจตนา และใช้ค่าเดิมเมื่อ retry" ไม่ใช้ `x-mcp-header` กับฟิลด์นี้ ไม่จำเป็นต้องให้ intermediary มองเห็น
- ความหมายเทียบกับ IETF draft `draft-ietf-httpapi-idempotency-key-header-09` (สถานะ Active Internet-Draft ยังเป็น work in progress ไม่ใช่ RFC) [\[IDEM\]](https://datatracker.ietf.org/doc/draft-ietf-httpapi-idempotency-key-header/):
  - เก็บ fingerprint (hash ของ argument ที่ normalize แล้ว) ไว้กับ key โดยใช้คีย์ `(workspace_id, actor_user_id, tool_name, idempotency_key)`
  - key เดิม + fingerprint เดิม: คืนผลเดิมที่เก็บไว้ และตั้ง `idempotent_replay: true` โดยไม่ทำงานซ้ำ
  - key เดิม + payload ต่างไป: draft ให้ตอบ HTTP `422` [\[IDEM\]](https://datatracker.ietf.org/doc/draft-ietf-httpapi-idempotency-key-header/) ใน MCP ให้คืน tool execution error (`isError`) แทน เพราะเป็น business error ที่ model แก้ได้ [\[TOOLS\]](https://modelcontextprotocol.io/specification/2026-07-28/server/tools)
  - key เดิมที่ request แรกยังทำอยู่: draft ให้ตอบ `409` [\[IDEM\]](https://datatracker.ietf.org/doc/draft-ietf-httpapi-idempotency-key-header/) ใน MCP ให้คืน `isError` ว่า "กำลังดำเนินการ ให้เรียก `get_post` เพื่อดูสถานะ"
  - กำหนดอายุ key (เช่น 24-72 ชั่วโมง) และเขียนไว้ในเอกสาร ตามที่ draft แนะนำ [\[IDEM\]](https://datatracker.ietf.org/doc/draft-ietf-httpapi-idempotency-key-header/)
- `dry_run` ไม่ใช้หรือบันทึก idempotency key
- ระดับ Publishing Engine ยังต้องมี idempotency key ของ job แยกต่างหากสำหรับเรียก API ของแพลตฟอร์มโซเชียล [\[MP\]](../requirements/MASTER_PROMPT.md) key ของ MCP ใช้กันคำสั่งซ้ำจาก AI เท่านั้น

### 8.4 `dry_run`

- เพิ่ม `dry_run: boolean` (default `false`) ให้ `schedule_post`, `reschedule_post`, `cancel_post`, `approve_post`, `publish_post`, `retry_failed_post`, `delete_*`, `pause_queue`, `import_article` (ตาม [\[MP\]](../requirements/MASTER_PROMPT.md): "Dry Run สำหรับคำสั่งสำคัญ")
- เมื่อ `dry_run=true`: validate ทุกอย่าง (สิทธิ์, สถานะที่เปลี่ยนได้ เช่น ต้อง `APPROVED` ก่อน `SCHEDULED`, ช่วงเวลาชน, spec ของ media, rate limit ของแพลตฟอร์ม) แล้วคืน `structuredContent` schema เดียวกันพร้อม `dry_run: true`, `would_change`, `warnings` โดยไม่เปลี่ยนข้อมูลใด ๆ ยกเว้นบันทึก audit `action=<tool>.dry_run`
- `dry_run` ไม่ได้ทำให้ tool เป็น read-only annotation ของ tool ยังต้องตั้งตามพฤติกรรมเมื่อ `dry_run=false` [\[OAI-MCP\]](https://developers.openai.com/plugins/build/mcp-server) [\[OAI-REVIEW\]](https://developers.openai.com/plugins/deploy/app-review) เกณฑ์รีวิวของ OpenAI ยอมรับ dry-run ว่าเป็น safeguard ที่ใส่ใน justification ของ tool ที่ `destructiveHint: true` ได้ [\[OAI-REVIEW\]](https://developers.openai.com/plugins/deploy/app-review)
- ตัวเลือกสำหรับ workspace ที่ต้องการความปลอดภัยสูง: `publish_post` และ `delete_*` ต้องมี `confirmation_token` ที่ได้จากการเรียก `dry_run=true` ก่อน token นี้ต้อง sign แล้ว ผูกกับ user + hash ของ argument + อายุสั้น และใช้ได้ครั้งเดียว (เป็น handle ตาม [\[BP\]](https://modelcontextprotocol.io/docs/2026-07-28/tutorials/security/security_best_practices)) ใช้วิธีนี้เป็น policy เสริมจากการยืนยันของ ChatGPT/Claude ไม่ใช่ทดแทน

### 8.5 Audit logging

- MASTER_PROMPT กำหนดให้ทุก tool มี audit log [\[MP\]](../requirements/MASTER_PROMPT.md) และ repo มีตาราง `audit_logs` อยู่แล้ว ใช้ฟิลด์ `workspace_id, brand_id, actor_type, actor_user_id, actor_api_key_id, action, target_type, target_id, ip, user_agent, request_id, metadata` (ดู `internal/store/audit.sql.go`)
- สิ่งที่ควรบันทึกเพิ่มต่อ tool call: `actor_type="mcp_oauth"`, `metadata` = { `oauth_client_id` (เช่น URL CIMD ของ ChatGPT `https://chatgpt.com/oauth/client.json` [\[OAI-AUTH\]](https://developers.openai.com/plugins/build/auth)), `client_info` (name/version จาก `_meta` [\[CL\]](https://modelcontextprotocol.io/specification/2026-07-28/changelog)), `protocol_version`, `jsonrpc_id`, `tool`, `scopes_granted`, `scope_required`, `idempotency_key`, `idempotent_replay`, `dry_run`, `args_hash` + argument ที่ redact แล้ว, `is_error`, `error_code`, `duration_ms` }
- **ห้าม**บันทึก access token, refresh token, authorization code หรือ platform token [\[OAI-MCP\]](https://developers.openai.com/plugins/build/mcp-server) [\[ASEC\]](https://modelcontextprotocol.io/specification/2026-07-28/basic/authorization/security-considerations)
- เขียน audit ของคำสั่งที่เปลี่ยนข้อมูลใน transaction เดียวกับการเปลี่ยนสถานะ (ใช้ร่วมกับ transactional outbox ตาม [\[MP\]](../requirements/MASTER_PROMPT.md))
- ใช้ `Server.AddReceivingMiddleware` เก็บ method ที่ dispatch [\[GOSRV-SRC\]](https://github.com/modelcontextprotocol/go-sdk/blob/main/mcp/server.go) และบันทึก `401`/`403`/Origin reject/`HeaderMismatch` ที่ HTTP middleware ด้วย เพราะ `OnRequestSummary` ไม่ถูกเรียกเมื่อ request ถูกปฏิเสธก่อนถึง SDK [\[GOSTREAM\]](https://github.com/modelcontextprotocol/go-sdk/blob/main/mcp/streamable.go) บันทึกเหตุการณ์ขอ scope เพิ่ม (scope ที่ขอและที่ได้) พร้อม correlation ID ตามที่ MCP แนะนำ [\[BP\]](https://modelcontextprotocol.io/docs/2026-07-28/tutorials/security/security_best_practices)

### 8.6 เรื่องอื่นที่ควรตัดสินใจ

- **งานยาว**: `publish_post` เข้าคิว background job แล้วคืน `status: QUEUED` ทันที ให้ model ใช้ `get_post` ติดตามผล เหตุผลคือ claude.ai มี timeout 240 วินาที [\[CL-BUILD\]](https://claude.com/docs/connectors/building) และใน `2026-07-28` Tasks ย้ายไปเป็น extension แยก (`io.modelcontextprotocol/tasks`) [\[CL\]](https://modelcontextprotocol.io/specification/2026-07-28/changelog) **UNVERIFIED**: ChatGPT รองรับ Tasks extension หรือไม่ จึงไม่ควรพึ่ง extension นี้
- **เวลา**: รับ `scheduled_at` เป็น RFC 3339 ที่มี offset และคืนเวลาที่ resolve แล้วทั้ง UTC และเวลาท้องถิ่นของ workspace (ค่าเริ่มต้น `Asia/Bangkok`) เพื่อให้ผู้ใช้ตรวจคำสั่งภาษาไทยอย่าง "พรุ่งนี้ 09:00 น." ได้ก่อนยืนยัน [\[MP\]](../requirements/MASTER_PROMPT.md)
- **ไม่ใช้ elicitation ขอข้อมูลลับ** (ตาม [\[OAI-MCP\]](https://developers.openai.com/plugins/build/mcp-server))
- **รองรับ `search`/`fetch`** ถ้าต้องการให้ใช้กับ company knowledge หรือ deep research ได้ เช่น ค้นโพสต์และรายงาน analytics โดยใช้ schema ของ OpenAI [\[OAI-APIMCP\]](https://developers.openai.com/api/docs/mcp)
- **Self-hosted**: ChatGPT และ Claude เชื่อมต่อจาก cloud ของผู้ให้บริการ server จึงต้องมี HTTPS สาธารณะบนพอร์ต 443 สำหรับ Claude [\[CL-HELP\]](https://support.claude.com/en/articles/11175166-get-started-with-custom-connectors-using-remote-mcp) หรือใช้ Secure MCP Tunnel ของ OpenAI [\[OAI-HELP\]](https://help.openai.com/en/articles/12584461-connecting-custom-mcp-servers-in-chatgpt) หรือ MCP tunnel ของ Claude ที่มีเฉพาะแผน Enterprise [\[CL-HELP\]](https://support.claude.com/en/articles/11175166-get-started-with-custom-connectors-using-remote-mcp) AS ต้องเข้าถึงได้จาก egress IP ของผู้ให้บริการด้วย [\[CL-AUTH\]](https://claude.com/docs/connectors/building/authentication)

## 9. รายการ UNVERIFIED ที่ต้องตรวจต่อ

| # | เรื่อง | วิธีตรวจ |
| - | - | - |
| U1 | แผน Plus/Pro/Go/Free ของ ChatGPT เพิ่ม custom MCP server ที่มี write action ได้หรือไม่ | ลองกับบัญชีจริง หรือดู [\[OAI-HELP\]](https://help.openai.com/en/articles/12584461-connecting-custom-mcp-servers-in-chatgpt) และ [\[OAI-PLUGINS\]](https://help.openai.com/en/articles/20001256-plugins-in-chatgpt) ใหม่ก่อน release |
| U2 | `MCP-Protocol-Version` ที่ ChatGPT และ Claude ส่งมาจริง | log header + `_meta` ใน staging |
| U3 | ChatGPT ทำ step-up เมื่อได้ HTTP `403 insufficient_scope` หรือไม่ | ทดสอบตามหัวข้อ 8.2 ข้อ 4 |
| U4 | `destructiveHint` / `idempotentHint` มีผลกับการยืนยันใน ChatGPT หรือไม่ | ทดสอบ tool ที่มี hint ต่างกัน |
| U5 | ChatGPT และ Claude ส่ง `Origin` header หรือไม่ | log header ใน staging |
| U6 | `mark3labs/mcp-go` รองรับ `2026-07-28` หรือไม่ (ถ้าจะใช้เป็นทางเลือก) | release notes ของ mcp-go |
| U7 | ChatGPT รองรับ Tasks extension หรือไม่ | เอกสาร OpenAI / ทดสอบ |
| U8 | ความหมายของ tag `2024-10-07` ใน GitHub releases | release notes ของ tag นั้น |

## แหล่งอ้างอิง (เข้าถึงทั้งหมดเมื่อ 2026-12-21)

| Key | แหล่ง | URL |
| - | - | - |
| V | MCP: Versioning (2026-07-28) | <https://modelcontextprotocol.io/docs/2026-07-28/learn/versioning.md> |
| REL | GitHub releases ของ spec repo (ข้อมูลจาก GitHub API) | <https://github.com/modelcontextprotocol/modelcontextprotocol/releases> |
| CL | MCP 2026-07-28: Key Changes (changelog) | <https://modelcontextprotocol.io/specification/2026-07-28/changelog> |
| SHTTP | MCP 2026-07-28: Streamable HTTP | <https://modelcontextprotocol.io/specification/2026-07-28/basic/transports/streamable-http> |
| SHTTP25 | MCP 2025-11-25: Transports (Streamable HTTP) | <https://modelcontextprotocol.io/specification/2025-11-25/basic/transports> |
| VER | MCP 2026-07-28: Versioning and Compatibility | <https://modelcontextprotocol.io/specification/2026-07-28/basic/versioning> |
| DEP | MCP 2026-07-28: Deprecated Features | <https://modelcontextprotocol.io/specification/2026-07-28/deprecated> |
| AUTH | MCP 2026-07-28: Authorization | <https://modelcontextprotocol.io/specification/2026-07-28/basic/authorization> |
| ASD | MCP 2026-07-28: Authorization Server Discovery | <https://modelcontextprotocol.io/specification/2026-07-28/basic/authorization/authorization-server-discovery> |
| REG | MCP 2026-07-28: Client Registration | <https://modelcontextprotocol.io/specification/2026-07-28/basic/authorization/client-registration> |
| ASEC | MCP 2026-07-28: Authorization Security Considerations | <https://modelcontextprotocol.io/specification/2026-07-28/basic/authorization/security-considerations> |
| BP | MCP: Security Best Practices (2026-07-28) | <https://modelcontextprotocol.io/docs/2026-07-28/tutorials/security/security_best_practices> |
| BP25 | MCP: Security Best Practices (2025-11-25), Session Hijacking | <https://modelcontextprotocol.io/docs/2025-11-25/tutorials/security/security_best_practices#session-hijacking> |
| TOOLS | MCP 2026-07-28: Tools | <https://modelcontextprotocol.io/specification/2026-07-28/server/tools> |
| SCHEMA | MCP schema.ts 2026-07-28 (`ToolAnnotations`, `Tool`) | <https://github.com/modelcontextprotocol/modelcontextprotocol/blob/main/schema/2026-07-28/schema.ts> |
| PAG | MCP 2026-07-28: Pagination | <https://modelcontextprotocol.io/specification/2026-07-28/server/utilities/pagination> |
| GOREL | go-sdk releases v1.9.1 / v1.9.0 / v1.8.0 | <https://github.com/modelcontextprotocol/go-sdk/releases> |
| GOREADME | go-sdk README (Version Compatibility) | <https://github.com/modelcontextprotocol/go-sdk/blob/main/README.md> |
| GOPROTO | go-sdk docs/protocol.md (Lifecycle, Streamable, Authorization, Security) | <https://github.com/modelcontextprotocol/go-sdk/blob/main/docs/protocol.md> |
| GOSRV | go-sdk docs/server.md (Tools, Pagination) | <https://github.com/modelcontextprotocol/go-sdk/blob/main/docs/server.md> |
| GOSTREAM | go-sdk mcp/streamable.go (`StreamableHTTPOptions`) | <https://github.com/modelcontextprotocol/go-sdk/blob/main/mcp/streamable.go> |
| GOAUTH | go-sdk auth/auth.go (`RequireBearerToken`, `TokenInfo`) | <https://github.com/modelcontextprotocol/go-sdk/blob/main/auth/auth.go> |
| GOTYPES | go-sdk mcp/protocol.go (`Tool`, `ToolAnnotations`, `CallToolResult`) | <https://github.com/modelcontextprotocol/go-sdk/blob/main/mcp/protocol.go> |
| GOSRV-SRC | go-sdk mcp/server.go (`ServerOptions`, `AddReceivingMiddleware`, `AddTool`) | <https://github.com/modelcontextprotocol/go-sdk/blob/main/mcp/server.go> |
| GOMOD | go-sdk go.mod | <https://github.com/modelcontextprotocol/go-sdk/blob/main/go.mod> |
| GOCSRF | Go net/http `CrossOriginProtection` (csrf.go) | <https://github.com/golang/go/blob/master/src/net/http/csrf.go> |
| OAI-AUTH | OpenAI Plugins: Authentication | <https://developers.openai.com/plugins/build/auth> |
| OAI-MCP | OpenAI Plugins: Build an MCP server | <https://developers.openai.com/plugins/build/mcp-server> |
| OAI-CUSTOM | OpenAI API docs: Add custom MCP server (อดีตหน้า developer mode) | <https://developers.openai.com/api/docs/guides/custom-mcp-server> |
| OAI-HELP | OpenAI Help: Connecting custom MCP servers in ChatGPT | <https://help.openai.com/en/articles/12584461-connecting-custom-mcp-servers-in-chatgpt> |
| OAI-CONNECT | OpenAI Plugins: Connect and test your plugin | <https://developers.openai.com/plugins/deploy/connect-chatgpt> |
| OAI-APIMCP | OpenAI: Building MCP servers for plugins and API integrations (search/fetch) | <https://developers.openai.com/api/docs/mcp> |
| OAI-REVIEW | OpenAI Plugins: Remote MCP server review requirements | <https://developers.openai.com/plugins/deploy/app-review> |
| OAI-PLUGINS | OpenAI Help: Plugins in ChatGPT | <https://help.openai.com/en/articles/20001256-plugins-in-chatgpt> |
| OAI-QS | OpenAI Plugins: Quickstart | <https://developers.openai.com/plugins/quickstart> |
| CL-HELP | Claude Help: Get started with custom connectors using remote MCP | <https://support.claude.com/en/articles/11175166-get-started-with-custom-connectors-using-remote-mcp> |
| CL-BUILD | Claude Docs: Build an MCP server for Claude | <https://claude.com/docs/connectors/building> |
| CL-AUTH | Claude Docs: Authentication for connectors | <https://claude.com/docs/connectors/building/authentication> |
| CL-LAZY | Claude Docs: Lazy authentication for MCP servers | <https://claude.com/docs/connectors/building/lazy-authentication> |
| CL-REVIEW | Claude Docs: Connector pre-submission checklist | <https://claude.com/docs/connectors/building/review-criteria> |
| IDEM | IETF draft-ietf-httpapi-idempotency-key-header-09 (Active I-D) | <https://datatracker.ietf.org/doc/draft-ietf-httpapi-idempotency-key-header/> |
| MP | Dream Social MASTER_PROMPT หัวข้อ 6.7 และ 10 (ไฟล์ภายใน repo) | [../requirements/MASTER_PROMPT.md](../requirements/MASTER_PROMPT.md) |

หมายเหตุวิธีวิจัย: หน้าเอกสารของ modelcontextprotocol.io, developers.openai.com และ claude.com ดึงในรูป Markdown (`.md`) จาก URL เดียวกับที่อ้างไว้ ส่วนข้อมูล release และ source code ของ go-sdk อ่านจาก GitHub API และ raw.githubusercontent.com ของ branch `main` ณ วันที่ตรวจ
