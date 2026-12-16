# 블루팀 자산 연결·수집·룰 생성 기능 명세

작성 2026-12-16. 구현 담당: Codex. 기준 코드: GitHub `gskwak/artex-ko`의 `main`(merge 커밋 `0b8e3c0`, 블루팀 브랜치 `a626260`과 같은 내용).

## 1. 목표

자산 탭 하나에서 다음 흐름이 끝까지 돌아가게 한다.

1. 자산을 등록한다.
2. 그 자산에 수집 에이전트를 설치하고, 인증된 연결을 맺는다.
3. 로그 수집 설정을 정하면, 에이전트가 로그를 모아 ARTEX로 보낸다.
4. 패킷 수집 설정을 정하면, 에이전트가 트래픽을 모아 ARTEX로 보낸다.
5. 블루팀 에이전트(LLM)가 들어온 로그와 패킷을 보고, 분석에 필요한 탐지 룰과 수집 필터를 만들어 제안한다.
6. 사람이 승인하면 룰과 필터가 등록·적용된다.

## 2. 지금 코드에 있는 것과 없는 것

2026-12-16에 `main`을 읽고 확인한 내용이다.

| 기능 | 현재 상태 | 근거 |
|---|---|---|
| 자산 등록 | **있음.** 다만 기록만 한다. 종류·식별자·이름·상태·메모 필드뿐이고, 연결·인증 개념이 없다 | `db/blue_assets.go`의 `BlueAsset` |
| 이벤트 수집 | **일부 있음.** 파일 업로드, 인증된 API로 넣기(`POST /api/blue/events/import`), 관리자가 등록한 HTTP JSONL 주소를 서버가 주기적으로 가져오기(pull) | `server/blue_sources.go`, `db/blue_sources.go` |
| 수집 소스 인증 | **없음.** 소스별 인증 헤더를 지원하지 않는다고 문서에 적혀 있다 | `docs/blue-team-architecture.md` "The current connector does not provide per-source authentication headers or network packet capture." |
| 로그 수집 설정·전송 (자산 쪽) | **없음.** 자산에서 로그를 모아 보내는 에이전트가 없다 | - |
| 패킷 수집 | **없음.** 트래픽 화면은 이미 가져온 이벤트를 보여 주기만 한다 | `server/blue_traffic.go` 주석 "Capture and ingestion still happen through the existing Blue event import API." |
| 탐지 룰 | **있음.** 사람이 만든다. 단일 필드 폼과 Sigma 일부 문법 지원. 시험(test)·실행(run) 가능 | `blue/detection/`, `docs/blue-team-detection-rules.md` |
| LLM이 룰·필터를 만들어 등록 | **없음.** 블루 채팅과 사건 분석은 도구 없이 "탐지 아이디어 초안"을 글로 낼 뿐이다 | `server/blue_chat.go`의 `blueChatSystem` |
| 대응 조치 승인 | **있음.** 사람이 승인·거절을 기록한다. 실제 실행은 하지 않는다 | `POST /api/blue/actions/{id}/decision` |

결론: 1번(자산 등록)과 6번 일부(사람 승인 방식)만 있다. 2~5번은 새로 만들어야 한다.

## 3. 전체 구조

```
[자산 호스트]                                  [ARTEX 서버]
 artex-collector ── HTTPS, 자산 자격증명 ──▶  /api/blue/agent/*  ──▶ blue_events (asset_id 확정)
   ├ 로그 수집기 (파일·이벤트 로그·journald·Docker)                    ├ 탐지 룰 평가 → 경보
   └ 패킷 수집기 (메타데이터 요약 / pcap 링버퍼)                        └ 룰·필터 생성 에이전트 → 초안 → 사람 승인
   ▲ 설정은 에이전트가 주기적으로 가져감 (선언형 설정만, 명령 실행 없음)
```

- **푸시 방식.** 에이전트가 서버로 보낸다. 서버가 자산에 들어가지 않으므로, 자산 쪽에 열린 포트가 필요 없다.
- **설정은 선언형.** 서버는 "무엇을 모을지"만 내려보낸다. 에이전트에게 임의 명령을 실행시키는 통로는 만들지 않는다.

## 4. 기능별 명세

### 4.1 수집 에이전트 `artex-collector`

- 위치: `cmd/artex-collector/` (Go 단일 바이너리). Linux amd64·arm64, Windows amd64로 빌드한다. Docker 이미지도 하나 만든다.
- 실행: `artex-collector enroll --server <URL> --token <등록 토큰>`으로 한 번 등록하고, 이후 `artex-collector run`으로 상주한다.
- 하는 일: 하트비트, 설정 가져오기, 로그 수집·전송, 패킷 수집·전송, 전송 실패 시 로컬 디스크 버퍼(상한 있음)에 쌓았다가 다시 보내기.
- 하지 않는 일: 서버가 보낸 명령 실행, 원격 셸, 파일 쓰기(자기 상태 파일과 버퍼 제외).

### 4.2 자산 연결과 인증

1. 자산 상세 화면 **연결** 탭에서 "에이전트 연결"을 누르면, 서버가 **1회용 등록 토큰**을 만든다. 유효 시간 30분, 한 번 쓰면 끝난다. 화면에 OS별 설치·등록 명령을 보여 준다.
2. 에이전트가 등록 토큰으로 `POST /api/blue/agent/enroll`을 부르면, 서버는 그 자산 전용 **에이전트 자격증명**(무작위 비밀값)을 발급한다. 서버에는 해시만 저장한다.
3. 이후 모든 에이전트 요청은 이 자격증명으로 인증한다. 자격증명은 자산 하나에만 묶인다. 다른 자산 ID로 데이터를 보내면 거부한다.
4. 화면에서 연결 상태(온라인·오프라인·마지막 수신 시각·에이전트 버전·호스트 이름·OS)를 보여 준다. **자격증명 교체**와 **연결 해제(폐기)** 버튼을 둔다.
5. 에이전트 자격증명으로는 `/api/blue/agent/*`만 부를 수 있다. 관리자 API는 쓸 수 없다.

### 4.3 로그 수집 설정과 전송

자산 상세 **로그 수집** 탭에서 설정한다. 설정은 서버에 저장되고, 버전이 붙는다. 에이전트는 하트비트 응답으로 새 버전이 있는지 알고 가져간다.

| 설정 항목 | 내용 |
|---|---|
| 입력 | 파일 경로(glob, tail), Windows 이벤트 로그 채널, journald 유닛, Docker 컨테이너 로그 |
| 형식 | json, jsonl, plain, syslog, nginx/apache combined |
| 필드 매핑 | 원본 필드를 공통 필드(`event_type`, `severity`, `message`, `occurred_at`)로 옮기는 규칙 |
| 포함·제외 필터 | 필드 조건으로 보낼 것과 버릴 것을 정한다. 형식은 탐지 룰과 같은 조건식 |
| 전송 | 배치 크기, 전송 주기, 초당 상한 |

- 전송: `POST /api/blue/agent/logs`. 서버는 기존 정규화 함수(`blue/ingest`)로 처리하고, `blue_events`에 넣는다. 원본은 `raw`에 보존한다.
- `asset_id`는 **인증된 자격증명에서 정한다.** 기존 pull 소스는 원격이 보낸 `asset_id`를 믿지 않는데, 이 경로는 자격증명이 자산을 증명하므로 연결한다. 이 차이를 문서에 적는다.
- 들어온 이벤트에는 기존처럼 활성 탐지 룰을 바로 평가한다.

### 4.4 패킷 수집 설정과 전송

자산 상세 **패킷 수집** 탭에서 설정한다.

| 설정 항목 | 내용 |
|---|---|
| 인터페이스 | 에이전트가 보고한 인터페이스 목록에서 고른다 |
| BPF 필터 | 예: `tcp port 80 or tcp port 443` |
| 모드 | ① **메타데이터 요약**(기본값) ② **pcap 링버퍼** |
| 메타데이터 | 흐름 단위(5-tuple, 바이트·패킷 수, 시작·끝 시각), DNS 질의·응답, HTTP 메서드·호스트·경로·상태 코드·User-Agent, TLS SNI |
| 링버퍼 | 에이전트 디스크에 최근 N분 또는 N MB만 보관. 서버가 요청한 시간 구간만 올린다 |
| 페이로드 | 기본은 저장하지 않는다. 켜려면 경고를 보여 주고 명시적으로 동의받는다 |

- 메타데이터는 `POST /api/blue/agent/traffic`으로 보내고, `event_type`이 `network.flow`, `network.dns`, `network.http`, `network.tls`인 이벤트로 저장한다. 그러면 기존 **트래픽** 화면과 탐지 룰이 그대로 쓸 수 있다.
- pcap 구간은 `POST /api/blue/agent/pcap`으로 올린다. 파일로 저장하고 자산·사건에 연결한다. 크기 상한을 둔다. 사건 화면에서 다운로드할 수 있다.
- 캡처 라이브러리: `gopacket` + libpcap(Linux)·Npcap(Windows). 관리자 권한이 필요하다는 점과 설치 방법을 문서에 적는다. 권한이 없으면 에이전트가 상태로 보고하고, 로그 수집은 계속한다.

### 4.5 룰·필터 생성 에이전트

자산 상세 **룰·필터 제안** 탭과 사건 화면에서 실행한다.

- **입력** (모두 읽기 전용, 상한 있음)
  - 자산 정보: 종류, 이름, 메모, 연결된 수집 설정
  - 최근 이벤트 표본: 로그와 트래픽, 종류별 최대 N건. 신뢰할 수 없는 데이터로 표시해서 넘긴다
  - 기존 탐지 룰 목록
  - 선택: 레드팀 작업 결과(같은 자산을 공격한 기록)
- **출력**
  1. 탐지 룰 초안: 지원하는 Sigma 일부 문법으로 작성. 이유, 관련 MITRE ATT&CK 기법 ID, 예상 오탐을 함께 적는다
  2. 수집 필터 초안: 로그 포함·제외 조건, BPF 필터. 지금 놓치고 있는 데이터나 줄여도 되는 잡음을 근거로 든다
- **자동 시험.** 초안을 보여 주기 전에 서버가 저장된 이벤트로 룰을 시험한다. 일치 건수와 일치 예시를 초안 옆에 붙인다. 문법 오류인 초안은 버리고 이유를 남긴다.
- **승인.** 룰은 `draft` 상태로 만들고 꺼 둔다. 사람이 승인해야 켜진다. 수집 필터도 승인해야 새 설정 버전이 되어 에이전트로 내려간다. 거절도 기록한다.
- **기록.** 실행마다 입력 범위, 모델, 출력, 승인 결과를 기존 LLM 기록에 남긴다.
- **도구 제한.** 이 에이전트는 셸, 네트워크, 쓰기 도구를 받지 않는다. 룰 등록과 설정 변경은 서버 코드가 승인 뒤에만 한다.

### 4.6 (2단계) 검증 루프

CTEM의 검증(Validation) 단계에 해당한다. 1단계가 끝난 뒤 진행한다.

- 같은 자산에 레드팀 작업을 돌린 뒤, 그 시간 동안 어떤 공격 단계에 경보가 났는지 자동으로 맞춰 본다.
- 자산별로 "공격 단계 n개 중 m개 탐지" 표를 만든다. 탐지되지 않은 단계는 4.5의 룰 생성 입력으로 넘긴다.
- 룰을 승인한 뒤 같은 공격을 다시 돌려, 탐지율이 올랐는지 기록한다.

## 5. 데이터 모델 추가

| 테이블 | 주요 컬럼 |
|---|---|
| `blue_asset_agents` | id, asset_id, credential_hash, status, hostname, os, version, interfaces(json), last_seen_at, revoked_at |
| `blue_enrollment_tokens` | id, asset_id, token_hash, expires_at, used_at |
| `blue_collection_configs` | id, asset_id, kind(`log`·`packet`), version, spec(json), created_by(`human`·`agent-draft`), approved_at |
| `blue_rules` 변경 | `status`(`draft`·`active`·`rejected`), `origin`(`manual`·`agent`), `rationale`, `attack_ids` 추가 |
| `blue_pcap_files` | id, asset_id, case_id, start_at, end_at, size, sha256, path |

마이그레이션은 기존 데이터를 건드리지 않는 추가 방식으로 한다.

## 6. API 추가

| 경로 | 인증 | 용도 |
|---|---|---|
| `POST /api/blue/assets/{id}/enrollment-tokens` | 관리자 | 등록 토큰 발급 |
| `GET /api/blue/assets/{id}/agent`, `POST .../agent/rotate`, `DELETE .../agent` | 관리자 | 연결 상태, 자격증명 교체, 폐기 |
| `GET, PUT /api/blue/assets/{id}/collection/{log|packet}` | 관리자 | 수집 설정 조회·저장(새 버전) |
| `POST /api/blue/assets/{id}/suggestions` | 관리자 | 룰·필터 생성 실행 |
| `GET /api/blue/suggestions/{id}`, `POST .../decision` | 관리자 | 초안 조회, 승인·거절 |
| `POST /api/blue/agent/enroll` | 등록 토큰 | 자격증명 발급 |
| `POST /api/blue/agent/heartbeat` | 에이전트 | 상태 보고, 새 설정 버전 알림 받기 |
| `GET /api/blue/agent/config` | 에이전트 | 현재 설정 가져오기 |
| `POST /api/blue/agent/logs`, `/traffic`, `/pcap` | 에이전트 | 데이터 전송 |

## 7. 화면

자산 상세 화면에 탭을 둔다: **개요 · 연결 · 로그 수집 · 패킷 수집 · 룰·필터 제안 · 활동**. 자산 목록에는 연결 상태 열을 추가한다. 한국어와 영어 메시지 파일을 함께 고친다.

## 8. 지켜야 할 것

1. 에이전트는 서버 지시로 명령을 실행하지 않는다. 설정은 스키마로 검증한 선언형 값만 받는다.
2. 자격증명은 자산마다 따로 발급하고, 해시로만 저장하고, 로그에 남기지 않는다.
3. 수집한 로그·패킷은 신뢰할 수 없는 데이터다. LLM에 넘길 때 지시로 따르지 않도록 기존 규칙을 그대로 적용한다.
4. 패킷 페이로드 저장은 기본으로 꺼 둔다.
5. 요청마다 크기·건수 상한을 둔다. 기존 import 상한(8 MiB, 500건)과 같은 수준에서 시작한다.
6. LLM이 만든 룰과 필터는 사람이 승인하기 전에는 켜지지 않는다.
7. 이 저장소는 공개 저장소다. 테스트용 비밀값이나 실제 주소를 커밋하지 않는다.

## 9. 완료 기준

단위 테스트와 함께, 아래 끝-끝 시나리오를 실제로 돌려 결과를 문서로 남긴다.

시험 대상은 같은 PC의 의도적 취약 서비스 **moa-market**이다(`C:\Users\user\Documents\vuln-market`, `127.0.0.1:8090`, nginx 접근 로그와 `logs/access.jsonl` 제공).

1. ARTEX 자산 탭에 moa-market을 등록하고, 등록 토큰으로 `artex-collector`를 연결한다. 화면에 온라인으로 보인다.
2. 로그 수집 설정으로 `logs/access.jsonl`과 nginx 접근 로그를 지정한다. 이벤트가 `asset_id`가 붙은 채 들어온다.
3. 패킷 수집을 메타데이터 모드로 켠다. HTTP 요청이 트래픽 화면에 보인다.
4. moa-market의 PoC 하나(예: SQL 인젝션 `exploits/V1.py`)를 실행한다. 공격 요청이 로그와 트래픽 양쪽에 남는다.
5. 룰·필터 제안을 실행한다. SQL 인젝션 탐지 룰 초안이 나오고, 자동 시험 결과에 4번의 공격 요청이 일치 건으로 잡힌다.
6. 초안을 승인한다. 룰이 켜지고, PoC를 다시 돌리면 경보가 생긴다.
7. 자격증명을 폐기하면 에이전트의 전송이 거부된다.

## 10. 작업 순서 제안

1. 연결과 인증 (4.2) + 로그 수집 (4.3)
2. 패킷 메타데이터 수집 (4.4 ①)
3. 룰·필터 생성과 승인 (4.5)
4. pcap 링버퍼 (4.4 ②)
5. 검증 루프 (4.6)

단계마다 커밋하고, `docs/blue-team-architecture.md`와 `docs/blue-team-guide.md`의 해당 부분을 함께 고친다. 특히 "pull 소스는 원격의 asset_id를 믿지 않는다"는 규칙과, 에이전트 경로의 예외를 구분해 적는다.
