# ติดตั้ง Dream Social ทีละขั้น

[English](INSTALL.md) · [รายละเอียดเชิงเทคนิค](DEPLOYMENT.th.md) · [เชื่อมแต่ละแพลตฟอร์ม](CONNECT_PLATFORMS.th.md)

คู่มือนี้พาติดตั้งบนเซิร์ฟเวอร์ของคุณ ตั้งแต่เครื่องเปล่าจนเปิดเว็บได้ ทำตามลำดับและคัดลอกคำสั่งไปวางได้เลย ในคู่มือใช้ `social.example.com` แทนโดเมนของคุณ

**แค่อยากลองก่อน?** ไม่ต้องมีเซิร์ฟเวอร์หรือโดเมน ดูหัวข้อ "ลองบนเครื่องของคุณ" ใน [README](../README.th.md) มีบัญชีจำลองให้ลองครบทุกขั้นตอนโดยไม่โพสต์ออกไปที่ไหน

> **ทดสอบแค่ไหนแล้ว:** ติดตั้งบนเซิร์ฟเวอร์จริงแล้วหนึ่งเครื่อง (Ubuntu 24.04 อยู่หลัง Traefik ใบรับรอง HTTPS จริง AWS S3 และ Amazon SES) ยังไม่เคยลองแบบไม่มีเว็บเซิร์ฟเวอร์อื่นบนเครื่อง, หลัง nginx จริง, บน Debian และกับ Cloudflare R2 ถ้าขั้นตอนไหนไม่ตรง แจ้งได้ที่ [Issues](https://github.com/kittithon-p/dream-social/issues)

## 1. เตรียมของให้ครบก่อน

| ต้องมี | รายละเอียด |
|---|---|
| เซิร์ฟเวอร์ (VPS) | Ubuntu 24.04 หรือ Debian 12 อย่างน้อย 2 CPU, RAM 4 GB, ดิสก์ 40 GB (แนะนำ 4 CPU, 8 GB) และเข้าผ่าน SSH ได้ |
| โดเมน | เช่น `social.example.com` และเข้าไปแก้ DNS ได้ |
| ที่เก็บไฟล์แบบ S3 | สำหรับรูปและวิดีโอ เช่น AWS S3 หรือ Cloudflare R2 |
| อีเมลสำหรับส่ง (SMTP) | host, port, ชื่อผู้ใช้, รหัสผ่าน และอีเมลผู้ส่งที่ผู้ให้บริการอนุญาต ระบบใช้ส่งคำเชิญและลิงก์ตั้งรหัสผ่านใหม่ |
| โปรแกรมจัดการรหัสผ่าน | ไว้เก็บกุญแจเข้ารหัสในข้อ 8 |

เซิร์ฟเวอร์ ที่เก็บไฟล์ และบริการอีเมลอาจมีค่าใช้จ่ายตามผู้ให้บริการที่คุณเลือก

## 2. ชี้โดเมนมาที่เซิร์ฟเวอร์

ที่ผู้ให้บริการโดเมน เพิ่มระเบียนเดียว:

| ชนิด | ชื่อ | ค่า |
|---|---|---|
| `A` | `social` | IP ของเซิร์ฟเวอร์ |

ถ้าใช้ Cloudflare ให้ตั้งเป็น **DNS only** (เมฆสีเทา) ไว้ก่อน ระบบจะขอใบรับรอง HTTPS เองตอนติดตั้ง

## 3. เตรียมเซิร์ฟเวอร์

เข้าเซิร์ฟเวอร์ด้วย SSH แล้วดูว่ามี Docker หรือยัง:

```bash
sudo docker compose version
```

ถ้าขึ้นเลขเวอร์ชัน ข้ามไปหัวข้อถัดไปได้ ถ้ายังไม่มี ให้ติดตั้งบน Ubuntu ตามนี้ (จาก[คู่มือของ Docker](https://docs.docker.com/engine/install/ubuntu/) ส่วน Debian ใช้[หน้านี้](https://docs.docker.com/engine/install/debian/)):

```bash
sudo apt update
sudo apt install ca-certificates curl git
sudo install -m 0755 -d /etc/apt/keyrings
sudo curl -fsSL https://download.docker.com/linux/ubuntu/gpg -o /etc/apt/keyrings/docker.asc
sudo chmod a+r /etc/apt/keyrings/docker.asc
sudo tee /etc/apt/sources.list.d/docker.sources <<EOF
Types: deb
URIs: https://download.docker.com/linux/ubuntu
Suites: $(. /etc/os-release && echo "${UBUNTU_CODENAME:-$VERSION_CODENAME}")
Components: stable
Architectures: $(dpkg --print-architecture)
Signed-By: /etc/apt/keyrings/docker.asc
EOF
sudo apt update
sudo apt install docker-ce docker-ce-cli containerd.io docker-buildx-plugin docker-compose-plugin
```

จากนั้นดึงโค้ดมาไว้ที่ `/opt/dream-social`:

```bash
sudo git clone https://github.com/kittithon-p/dream-social.git /opt/dream-social
cd /opt/dream-social
```

คำสั่งทุกข้อหลังจากนี้ให้รันในโฟลเดอร์นี้ และเปิดพอร์ต **80** กับ **443** ในไฟร์วอลล์ของเซิร์ฟเวอร์และของผู้ให้บริการด้วย สคริปต์ไม่แก้ไฟร์วอลล์ให้

## 4. ตั้งที่เก็บไฟล์

สร้าง bucket ใหม่สำหรับ Dream Social โดยเฉพาะ และเก็บเป็นแบบส่วนตัว จากนั้นให้สคริปต์เขียนค่าที่ต้องใช้ (เปลี่ยนชื่อ bucket กับโดเมนเป็นของคุณ):

```bash
sudo scripts/ops/s3-json.sh ชื่อ-bucket https://social.example.com
sudo cat var/install/s3-policy.json var/install/s3-cors.json
```

**AWS S3**

1. ตอนสร้าง bucket เปิด *Block all public access* ไว้ตามเดิม และจำ Region ไว้
2. bucket → **Permissions** → **Cross-origin resource sharing (CORS)** → Edit วางเฉพาะส่วนตั้งแต่ `[` ถึง `]` ใน `s3-cors.json`
3. bucket → **Management** → **Create lifecycle rule** ใส่ prefix `incoming/` และให้ไฟล์หมดอายุหลัง 1 วัน (ลบไฟล์อัปโหลดที่ค้าง)
4. ใน IAM สร้าง policy จาก `s3-policy.json` สร้างผู้ใช้ใหม่ที่มี policy นี้อย่างเดียว แล้วสร้าง access key

**Cloudflare R2**

1. หน้า R2 → **API Tokens** → สร้าง token แบบ **Object Read & Write** ที่ใช้ได้กับ bucket นี้อย่างเดียว จะได้ Access Key ID กับ Secret Access Key
2. ตั้งค่า bucket → **CORS Policy** วางส่วนตั้งแต่ `[` ถึง `]` ใน `s3-cors.json`
3. ตั้งค่า bucket → **Object Lifecycle Rules** ให้ลบไฟล์ใต้ `incoming/` หลัง 1 วัน
4. จด Endpoint ไว้ หน้าตาแบบ `https://<account>.r2.cloudflarestorage.com` ส่วน Region ใช้ `auto`

เก็บกุญแจทั้งสองค่าในโปรแกรมจัดการรหัสผ่าน จะใช้ในข้อ 6

## 5. ตรวจเครื่องก่อนติดตั้ง

คำสั่งนี้แค่ดู ไม่เปลี่ยนอะไร:

```bash
sudo scripts/ops/install.sh --check
```

| ขึ้นต้นด้วย | หมายความว่า |
|---|---|
| `ok` | ผ่าน |
| `note` | ควรอ่าน แต่ติดตั้งต่อได้ |
| `STOP` | ต้องแก้ก่อน ดู[วิธีแก้](#problems) |

## 6. ติดตั้ง

การติดตั้งครั้งแรกใช้เวลาราว 10–40 นาที ให้รันใน `tmux` เพื่อไม่ให้หยุดกลางทางถ้า SSH หลุด:

```bash
sudo apt install tmux
tmux new -s install
sudo scripts/ops/install.sh
```

ถ้าหลุด ให้เข้า SSH ใหม่แล้วพิมพ์ `tmux attach -t install`

สคริปต์จะถามตามลำดับนี้ ค่าใน `[ ]` คือค่าที่ใช้ถ้ากด Enter เฉยๆ:

| คำถาม | ตอบ |
|---|---|
| Domain of this installation | `social.example.com` ไม่ต้องใส่ `https://` |
| Your e-mail address | อีเมลของคุณ ใช้แจ้งเรื่องใบรับรองและรับอีเมลทดสอบ |
| SMTP host, port, Encryption | ตามผู้ให้บริการอีเมล ส่วนใหญ่เป็นพอร์ต `587` กับ `starttls` |
| SMTP user name, password | ตามผู้ให้บริการอีเมล |
| Sender | ผู้ส่งที่ผู้ให้บริการอนุญาต เช่น `Dream Social <no-reply@example.com>` |
| Bucket name, Region | จากข้อ 4 (R2 ใส่ Region เป็น `auto`) |
| Endpoint address | AWS กด Enter ผ่านได้ ส่วน R2 ใส่ Endpoint |
| Access key id, Secret access key | จากข้อ 4 |
| Path-style addresses? | กด Enter (`false`) ใส่ `true` เฉพาะ MinIO และบริการคล้ายกัน |
| E-mail of the owner, Password | บัญชีที่คุณจะใช้เข้าระบบ รหัสผ่านอย่างน้อย 12 ตัว |
| Time zone, Language | เช่น `Asia/Bangkok` และ `th` |
| Where to copy backups | กด Enter ถ้ายังไม่มีที่เก็บสำรอง ดู[การสำรองข้อมูล](#backup) |

รหัสผ่านและกุญแจจะไม่แสดงบนจอตอนพิมพ์ ส่วนรหัสภายในของระบบ สคริปต์สุ่มให้เอง ก่อนเริ่มระบบ สคริปต์จะตรวจ DNS ลองเขียนและลบไฟล์ใน bucket และส่งอีเมลทดสอบหาคุณ

**รันซ้ำได้** ถ้าหยุดกลางทาง แก้ปัญหาแล้วรันคำสั่งเดิม สคริปต์จะเก็บคำตอบเดิมไว้และถามเฉพาะที่ขาด ถ้าตอบอะไรผิดไป ให้แก้ในไฟล์ด้วย `sudo nano .env` แล้วรันใหม่

## 7. ถ้ามีเว็บอื่นอยู่บนเครื่องเดียวกัน

ข้ามข้อนี้ได้ถ้าเซิร์ฟเวอร์มีแค่ Dream Social

**Traefik ที่อ่าน label ของ Docker** (แบบที่ผู้ให้บริการ VPS ติดตั้งมาให้ทั่วไป รวมถึงแบบใช้ host network): สคริปต์จะตรวจพบเอง ใส่ label ให้ container ของตัวเอง คุณไม่ต้องทำอะไรเพิ่ม สคริปต์อ่านแค่ argument ตอนเริ่ม Traefik และไม่แก้หรือ restart ของเดิม Traefik จะขอใบรับรองตอนมีคนเปิดเว็บครั้งแรก ถ้ามี container อื่นใช้โดเมนของคุณอยู่แล้ว สคริปต์จะหยุดและบอก ถ้า Traefik อยู่หลัง Cloudflare โดยไม่ได้ตั้ง `forwardedHeaders.trustedIPs` ผู้ใช้ทุกคนจะมี IP ของ Cloudflare ให้ตั้งค่านั้นที่ Traefik

**เว็บเซิร์ฟเวอร์แบบอื่น:** ถ้า nginx, Caddy หรือ Traefik ที่ไม่ได้เปิด Docker provider ใช้พอร์ต 80 กับ 443 อยู่ สคริปต์จะไม่แตะของเดิม แต่จะเขียนค่าที่ต้องเพิ่มไว้ให้ใน `var/install/`:

| เว็บเซิร์ฟเวอร์ | ไฟล์ |
|---|---|
| nginx | `var/install/nginx.conf` |
| Caddy | `var/install/Caddyfile.site` |
| Traefik | `var/install/traefik.yml` |

นำไปเพิ่มในการตั้งค่าของเว็บเซิร์ฟเวอร์เดิม แล้ว reload สำหรับ nginx ต้องขอใบรับรองเองด้วย เช่น `sudo certbot --nginx -d social.example.com`

## 8. ตรวจหลังติดตั้ง

1. **เก็บกุญแจเข้ารหัสทันที** รัน `sudo grep ENCRYPTION_KEYS .env` แล้วคัดลอกไปไว้ในโปรแกรมจัดการรหัสผ่าน ถ้ากุญแจนี้หาย บัญชีโซเชียลที่เชื่อมไว้จะอ่านไม่ได้อีก แม้มีไฟล์สำรอง
2. เปิด `https://social.example.com` แล้วเข้าสู่ระบบ
3. **ตั้งค่า → ความปลอดภัย** เปิดการยืนยันสองขั้นตอน (2FA)
4. **ตั้งค่า → ตั้งค่าเซิร์ฟเวอร์** ดูว่ายังขาดอะไร ถ้าเตือนเรื่องที่อยู่ของสื่อ ให้ใส่ `CSP_MEDIA_ORIGINS` ใน `.env` แล้วรัน `sudo docker compose up -d` สำหรับ AWS ค่าคือ `https://ชื่อ-bucket.s3.region.amazonaws.com`
5. **คลังสื่อ** ลองอัปโหลดรูปและวิดีโอสั้นอย่างละไฟล์
6. **ทีม** เชิญอีเมลอื่นของคุณ แล้วดูว่าอีเมลมาถึง (ดูในสแปมด้วย)

ถ้าใช้ Cloudflare ตอนนี้เปลี่ยนเป็น Proxied (เมฆสีส้ม) ได้ โดยตั้ง SSL/TLS เป็น **Full (strict)**

## 9. เริ่มโพสต์จริง

หลังติดตั้ง **การโพสต์จริงปิดอยู่** ต้องเปิดสองชั้น:

1. ในหน้า **บัญชีโซเชียล** เชื่อมบัญชีของคุณ Bluesky, Mastodon และ LINE OA เชื่อมได้เลย ส่วนแพลตฟอร์มอื่นต้องสมัครแอปก่อน ดู[วิธีของแต่ละเจ้า](CONNECT_PLATFORMS.th.md)
2. เปิดที่เซิร์ฟเวอร์: `sudo nano .env` เปลี่ยน `ALLOW_REAL_PUBLISHING` เป็น `true` บันทึก แล้วรัน `sudo docker compose up -d`
3. เปิดทีละบัญชี: หน้า **บัญชีโซเชียล** กด **เปิดเผยแพร่จริง**

ถ้าต้องหยุดทุกอย่างกะทันหัน กดหยุดฉุกเฉินในหน้า **คิวโพสต์**

## ดูแลหลังติดตั้ง

<a id="backup"></a>
### สำรองข้อมูล

สคริปต์ตั้งให้สำรองฐานข้อมูลทุกวันเวลา 02:15 ตามเวลาของเซิร์ฟเวอร์ ไว้ที่ `var/backups/` เก็บ 14 ไฟล์ล่าสุด **ไฟล์เหล่านี้อยู่บนเครื่องเดียวกับระบบ ถ้าเครื่องพังจะหายไปด้วย** ให้ตั้งสำเนานอกเครื่องตามด้านล่าง

```bash
sudo scripts/ops/backup.sh                              # สำรองเดี๋ยวนี้
systemctl list-timers dream-social-backup.timer         # ดูรอบถัดไป
```

**ให้คัดลอกไป S3 เองทุกวัน:**

1. สร้าง bucket ที่สองแบบส่วนตัว สำหรับไฟล์สำรองอย่างเดียว ถ้าได้ให้อยู่คนละ Region เปิด *Versioning* และตั้ง lifecycle ให้ไฟล์หมดอายุหลัง 30 วัน
2. สร้างผู้ใช้ IAM ใหม่ที่ทำได้แค่ `s3:PutObject` ใน bucket นี้ ถ้าเซิร์ฟเวอร์ถูกเจาะ กุญแจนี้จะอ่านหรือลบไฟล์สำรองเก่าไม่ได้
3. ติดตั้งโปรแกรม `aws` บนเซิร์ฟเวอร์ตาม[คู่มือของ AWS](https://docs.aws.amazon.com/cli/latest/userguide/getting-started-install.html)
4. ใส่ค่าลงไฟล์ด้วย `sudo nano /etc/dream-social/backup.env`:
   ```bash
   BACKUP_S3_URI=s3://ชื่อ-bucket-สำรอง/dream-social
   AWS_ACCESS_KEY_ID=...
   AWS_SECRET_ACCESS_KEY=...
   AWS_DEFAULT_REGION=ap-southeast-1
   ```
5. ให้ระบบเตือนถ้าสำเนานอกเครื่องหายไป แล้วลองรันทันที:
   ```bash
   sudo sed -i "s/REQUIRE_OFFSITE=0/REQUIRE_OFFSITE=1/" /etc/systemd/system/dream-social-backup.service
   sudo systemctl daemon-reload
   sudo systemctl start dream-social-backup.service
   sudo journalctl -u dream-social-backup.service -n 8        # ต้องเห็น "off-site: t"
   ```

อย่าเก็บ `ENCRYPTION_KEYS` ไว้ที่เดียวกับไฟล์สำรอง วิธีกู้คืนอยู่ในหัวข้อ Restore ของ [DEPLOYMENT.th.md](DEPLOYMENT.th.md)

### อัปเดต

```bash
cd /opt/dream-social
sudo scripts/ops/backup.sh
sudo git pull
sudo docker compose build
sudo docker compose up -d
sudo docker compose restart caddy
```

อ่าน [CHANGELOG](../CHANGELOG.md) ก่อนอัปเดตทุกครั้ง

### คำสั่งที่ใช้บ่อย

| อยากทำอะไร | คำสั่ง |
|---|---|
| ดูว่าทุกส่วนทำงานไหม | `sudo docker compose ps -a` (`migrate` ขึ้น `Exited (0)` คือปกติ) |
| ดู log | `sudo docker compose logs --tail 100 api worker scheduler` |
| หยุดชั่วคราว | `sudo docker compose stop` |
| เปิดอีกครั้ง | `sudo docker compose up -d` |
| ผู้ใช้ทำ 2FA หาย (ยืนยันตัวตนเขาก่อน) | `sudo docker compose run --rm api users reset-2fa อีเมล` |

<a id="problems"></a>
## เจอปัญหา

| ข้อความ | วิธีแก้ |
|---|---|
| `Docker is not installed` | ทำข้อ 3 |
| `Docker does not answer` | รัน `sudo systemctl start docker` และใช้ `sudo` นำหน้าสคริปต์ |
| `… is not installed (apt install …)` | รันคำสั่ง `sudo apt install` ตามที่ข้อความบอก |
| `processors`, `memory` หรือ `free disk` ขึ้น STOP | เครื่องเล็กเกินไป หรือดิสก์ว่างไม่ถึง 20 GB |
| `does not resolve` | DNS ยังไม่มา รอสักพักแล้วรันใหม่ ถ้ายังไม่ได้ ตรวจระเบียน `A` ในข้อ 2 |
| `points at …, not at this server` | ระเบียน `A` ชี้ผิดเครื่อง ถ้าเปิด proxy ของ Cloudflare อยู่โดยตั้งใจ ให้รัน `sudo DS_SKIP_DNS_CHECK=1 scripts/ops/install.sh` |
| `cannot list incoming/` หรือ `cannot write` | ตรวจชื่อ bucket, Region, Endpoint, กุญแจ และ policy ในข้อ 4 |
| `CORS does not let … upload` | ค่า CORS ในข้อ 4 ยังไม่ได้ใส่ หรือโดเมนไม่ตรง ต้องเป็น `https://social.example.com` ไม่มี `/` ต่อท้าย |
| `cannot send mail` | ตรวจ host, port, การเข้ารหัส, รหัสผ่าน และอีเมลผู้ส่ง ผู้ให้บริการ VPS บางรายปิดพอร์ตอีเมลไว้ด้วย |
| `.env is missing` ทั้งที่เคยติดตั้งแล้ว | นำไฟล์ `.env` เดิมกลับมา อย่าสร้างใหม่ เพราะกุญแจใหม่อ่านข้อมูลเดิมไม่ได้ |
| `did not become ready` | ดูสาเหตุด้วย `sudo docker compose logs migrate api` |
| เบราว์เซอร์เตือนเรื่องใบรับรอง | ตรวจว่าพอร์ต 80 และ 443 เปิดจากภายนอก แล้วดู `sudo docker compose logs --tail 50 caddy` |
| อัปโหลดรูปไม่ได้ | มักเป็น CORS รัน `sudo scripts/ops/install.sh --check` เพื่อตรวจซ้ำ |

ยังไม่หาย? เปิด [Issue](https://github.com/kittithon-p/dream-social/issues) พร้อมข้อความที่เห็น **อย่าแนบไฟล์ `.env` หรือกุญแจ** ถ้าเป็นช่องโหว่ความปลอดภัย ให้แจ้งตาม [SECURITY.md](../SECURITY.md)

## ถอนการติดตั้ง

```bash
sudo systemctl disable --now dream-social-backup.timer
sudo docker compose down          # หยุดและลบ container แต่ข้อมูลยังอยู่
```

ถ้าต้องการลบข้อมูลทั้งหมดด้วย ใช้ `sudo docker compose down -v` **คำสั่งนี้ลบฐานข้อมูลถาวร** คัดลอกไฟล์สำรองออกมาก่อน ไฟล์ใน bucket ต้องลบเองที่ผู้ให้บริการ
