# CHANGELOG


## v0.1.0 (2026-11-23)

最初の版。

- 足した口
  - Go (`github.com/aimglow/outside/go`、mock = `outsidemock`): Clock・Env・FS・Git・Proc・Workdir、ツールの入口 RunTool (使う環境の宣言 `outside.toml` を確かめ 外れていれば名乗って落ちる)。
  - TypeScript (`@aimglow/outside`、mock = `@aimglow/outside/mock`、Angular の口 = `@aimglow/outside/angular`): Clock・Http・Storage・Config。
  - Dart (`outside`、mock = `package:outside/mock.dart`): Clock・Http・Storage・Config (Flutter の iOS と Android 用。web は対象外)。
- 足した project: なし (最初の版)。
- 利用する project がやる事: まだ無い。組み込み方は kifune で確かめてから CLAUDE.md に書く。
- まだ無い物: lint の設定 (`lint/`)。

## v0.2.0 (2026-11-23)

- 足した物: Go の lint の設定 `lint/go/golangci.yml` (golangci-lint 2.x の forbidigo)。
  外を直に呼ぶ code (時計・env・機体・子 process・system の一時置き場・file) を落とし 口を通す code を通す。
  確かめ = `lint/go` の test が 落とす形と通す形の fixture に 実の golangci-lint を掛ける (TC-OUT-LINT-GO)。
- 足した project: なし。
- 利用する project がやる事: 今は無い (取り込み方は kifune で確かめてから CLAUDE.md に書く)。
- まだ無い物: TypeScript・Dart の lint の設定。

## v0.3.0 (2026-11-23)

足した project = kifune (#244 の tools/dbgate の付け替え)。

- 変えた: 判定不能の exit の番号を 2 から 3 にした (`ExitUndetermined = 3`)。kifune の段と ccark の検査の口が 3 = 判定不能のため。
- 足した: Git に `Resolve(ref)`・`ListAt(rev, dir)`・`ReadAt(rev, path)`。
- 足した: Workdir に `FS(path)` (作った作業場を根にした FS)。
- 足した: `workdir_root` に `$NAME/<相対 path>`。
- 直した: mock の文書の語を mock に揃えた。
- 決めた: 版の番号の意味 (0.x = どの project の main にも まだ入っていない間 / 1.0.0 = 最初の project の main に入る時)。

利用する project がやる事: 取り込む版を v0.3.0 に上げる (0.x の間は 意味を変える変更も MINOR = 版の意味は 設計書 versioning.meaning)。`ExitCode` の 2 を判定不能として読んでいる所は 3 に直す。Git・Workdir を自分で実装している型は 足した method を実装する (outside の mock を使っていれば 不要)。今 取り込んでいるのは kifune の branch だけ = kifune の #244 で 上げる。

## v0.4.0 (2026-11-23)

足した project = なし (全 project が取り込む lint を そろえた)。

- 足した: TypeScript の lint の設定 `lint/ts/eslint.config.js` (ESLint の flat config。Date.now・引数なしの new Date・setTimeout・setInterval・process.env・fetch・localStorage・sessionStorage・window / globalThis 越しの同じ物・fs と child_process の import を落とす)。
- 足した: Dart の lint `lint/dart` (`dart run outside_lint:check <dir>`。DateTime.now・Platform.environment・Process.run 等・File(...)・Directory(...)・Directory.systemTemp・HttpClient(...)・Timer(...) を 行で名指す。exit 0 / 1 / 3 = 判定不能)。

利用する project がやる事: 取り込む版を v0.4.0 に上げ、TypeScript は project の eslint.config.js に取り込み、Dart は 段で `dart run outside_lint:check lib` を回す。Go の lint は v0.2.0 から在る。

## v0.5.0 (2026-11-23)

足した project = kifune (#244 の tools/secretprobe の付け替え)。

- 足した: Proc の `Cmd.Stdin` (子 process の標準入力。秘密を disk にも argv にも載せずに渡す)。mock の Proc は 起こされた Cmd を `Cmds()` で返す (Stdin・Env・Dir まで test から読める)。
- 足した: `IOFS(FS)` (FS を io/fs.FS として読ませる)。kifune が tools/internal/iofs に作った口を 部品へ移した。
- 足した: lint の module の tag `lint/go/v0.5.0` (取り込む project は 版の代わりの仮の番号 (pseudo-version) を使わずに済む)。

利用する project がやる事: go.mod の outside を v0.5.0 に上げ、lint の module を `lint/go/v0.5.0` で取る。kifune は tools/internal/iofs を `outside.IOFS` に置き換える。


## v0.6.0 (2026-11-24)

足した: adapters 層 (`libs/platform`) の 名前と構成の検査 `lint/naming` (module `github.com/aimglow/outside/lint/naming`)。
規則の正本 = `lint/naming/naming/rules.go`。見る事 = 直下の dir 名が `<機能>-<依存先>-<runtime>` か・runtime ごとの 3 file (interface / real / mock) が直下か src・lib に在るか・lib の直下に src・lib・test・testdata 以外の dir が無いか・直下に dir 以外の file が無いか。
exit = 0 違反なし / 1 違反あり / 3 読めない (判定不能)。

利用する project がやる事: `.ccark-prepush.toml` に 1 段として宣言する。run = `go run github.com/aimglow/outside/lint/naming@v0.6.0 --root libs/platform`、reads = `libs/platform/**`。各 project で この検査を書かない。

## 部品ごとの版へ (2026-11-24)

版は 部品ごとの tag `<部品>/vX.Y.Z` で出す (部品の表 = `docs/developer/design.outside.yaml` の components)。
各 project は `scripts/sync-outside.sh <部品> <tag>` で 部品ごとに版を選び 自分の repo の中へ置く (検査のたびに網から取らない)。
版は `scripts/release.sh <部品> <major|minor|patch>` で切る。

- `lint/go`・`lint/ts`・`lint/dart` → `lint-go/`・`lint-ts/`・`lint-dart/` (中身は同じ)。最初の版 = 各 `v0.1.0`。
- `lint/naming` → `lint-platform/` (`lint-platform/v0.1.0`)。v0.6.0 の `lint/naming` から変えた所:
  - 検査は `check`、雛形の作成は `scaffold` (名前が通らなければ何も作らない)。
  - 決めるのは 3 つだけ (直下の dir 名 / 直下に dir 以外を置かない / runtime の 3 file)。lib の中の sub dir は見ない (v0.6.0 の「置いてよい dir」の規則は外した)。
  - project 固有の機能の語は repo の根の `outside-platform.toml` の `capabilities` に宣言する。中身を表さない語 (common・util・shared 等) は宣言できない。
  - 同じ runtime で同じ依存先が 2 つの機能に在れば 警告 (止めない)。
  - 外の module (BurntSushi/toml) は vendor で同梱。
  - 各 project の段 = `go -C libs/outside/lint-platform run . check --root ../../platform --vocab ../../../outside-platform.toml`。
- `docs` (`docs/deterministic-testing/`) = `docs/v0.1.0`。各 project の lint の除外を `libs/outside/` の全部品へ広げた (enforcement §3・§4)。
- `ts/`・`dart/` を `next/`・`angular/`・`flutter/` に分けるのは まだ (分けた時に 各部品の最初の版を出す)。`go/` は `go/v0.6.0` のまま。

## docs/v0.2.0・lint-platform/v0.1.0 のまま (2026-11-24)

- docs: 運用 (`reference.deterministic-testing.operations.md`) を 部品ごとの版の形へ書き直した (版の正本の表・版の発行・取り込み・依頼の流れ)。門番規約・製造規約 §4・目次の木を同じ形へ。adapters 層の lib を作る基準 (依存先に固有の取り決めを読み書きする時だけ。起こして終了コードを見るだけなら Proc) を adapters.md §0 に足した。
- 版を memory・CLAUDE.md・issue・agent の定義に書き写さない (版の正本 = tag・CHANGELOG.md・各 project の .outside-version)。
- scripts/release.sh: 打つ前に origin の tag を取り直す。部品の形でない tag が在れば止まる。部品の形でない古い tag (v0.1.0〜v0.6.0・lint/go/*・lint/naming/v0.6.0) は消した (参照している project が無い事を確かめた上で)。
- 利用する側がやる事: docs/v0.2.0 を取り込む。他の部品は変わらない。

## scripts・docs/v0.3.0 (2026-11-24)

- scripts/sync-outside.sh: 部品の test (Go の `*_test.go`・`testdata/`、TS の `*.test.*`・`*.spec.ts`、Dart の `*_test.dart`・`test/`) を写さない。写すと 取り込んだ project の test の検査 (ccark testguard 等) が 部品の test を その project の test として咎める (kifune #244 で実測)。
- 利用する側がやる事: outside の main の `scripts/sync-outside.sh` を写し直し、置いた部品を 同じ tag で取り込み直す (部品の test が消える)。docs は docs/v0.3.0。

## go/v0.7.0 (2026-11-24)

- 作業場の置き場 (outside.toml の workdir_root) が repo の中の相対 path なら 無ければ作る。$NAME で指す置き場は 今までどおり 無ければ判定不能 (exit 3)。
  理由: 隔離した環境 (ccark の land の段は CCARK_DATA を 空の使い捨ての dir にする) で $CCARK_DATA/<dir> を置き場にした tool が 置き場が無く止まった (kifune #244 で実測)。
  repo の中なら 新しい clone でも 同じ形で回る。
- Base に EnsureWorkdir を足した (nil なら Workdir と同じ)。RunToolWith に 自前の Base を渡す側は 足さなくても 今までどおり動く。
- 利用する側がやる事: tool の workdir_root を repo の中の相対 path (例 ".work/<tool>"、.gitignore に入れる) にする。$CCARK_DATA の下を置き場にしない (ccark が約束した置き場ではない)。

## docs/v0.4.0 (2026-11-24)

- test の書き方の規則の正本を ccark の `docs/conventions/test-writing.md`（全 project 共通、R0〜R7・V1〜V3）に一本化した。test-classification.md と app-rules.md §1 は 規則を自前で持たず 分類 A / B / C を その規則番号へ対応させるだけにした（規則集を 2 つにしない）。
- 利用する側がやる事: docs/v0.4.0 を取り込む。各 project の完了の条件に test-writing.md §6 の 4 条件（testguard-writing の段・棚卸し・Nx の入力の宣言・陽性対照）を入れる。

## docs/v0.5.0 (2026-11-24)

- operations.md §6 = 各 project の付け替えの完了の条件 (6 つの AND) を足した。issue の DoD は この節を指して書く。


## scripts・docs/v0.6.0 (2026-11-24)

- scripts/sync-outside.sh: 写した中身の指紋を `.outside-version` に書く (1 行目 = tag のまま / 2 行目 = `fingerprint sha256:<全体>` / 続く行 = `file <sha256> <path>`)。
  `sync-outside.sh --check <部品>` が 網に行かずに 置き場を数え直して照らす。exit 0 = 一致 / 1 = 違う (違う・増えた・消えた file を名指す) / 3 = 判定不能 (置き場・.outside-version・指紋の行が無い)。
  理由: 写しを編集しない決まりを 合流後の木で 機械で確かめ 古い branch の merge で写しが書き換わるのを land の段で止める (kifune #244 の頼み)。
- docs: 運用 (operations.md §2・§4) に 指紋と `--check` を足した。版は `.outside-version` の 1 行目 (`head -1`)。
- 利用する側がやる事: outside の main の `scripts/sync-outside.sh` を写し直し、置いた部品を 同じ tag で取り込み直す (指紋が書かれる。指紋の無い写しは `--check` が判定不能 = exit 3)。land の前の段に 部品ごとに `./scripts/sync-outside.sh --check <部品>` を置く。docs は docs/v0.6.0。

## next/v0.1.0・angular/v0.1.0・flutter/v0.1.0 (2026-11-24)

`ts/` を `next/` と `angular/` に、`dart/` を `flutter/` に分けた (部品 = runtime ごと、design.outside.yaml の components)。各部品の最初の版。

- 口の組 (3 部品とも同じ、design.outside.yaml の ports.frontend_and_mobile): Clock (now・setTimeout・clearTimeout)・Http (request)・Storage (get・set・remove)・Config (get)・IdGen (newId)。
  - 足した: IdGen。real = UUID v4 (TS は crypto.randomUUID、Dart は Random.secure)。mock = id-0001・id-0002 … (mock ごとに 1 から)。set (createRealSet・createMockSet / OutsideSet) に idGen を足した。
- next (`@aimglow/outside-next`、mock = `@aimglow/outside-next/mock`): Node と Next.js。Config の real は 渡した値 → process.env の順。dependencies は空。
- angular (`@aimglow/outside-angular`、mock = `@aimglow/outside-angular/mock`): browser。Config の real は 渡した値だけ (process を見ない)。`@angular/core` に依存しない = `ts/` に在った `provideOutside`・`OUTSIDE_*` の InjectionToken は持たない (DI の token は 各 project の adapters 層が持つ)。
- flutter (Dart の package 名は `outside` のまま、mock = `package:outside/mock.dart`): iOS と Android。dependencies は空 (`package:http` を外し Http の real は `dart:io` の HttpClient。口の形 HttpRequest・HttpResponse は同じ)。Config の real は 渡した値 (build 時) → 環境変数の順。
- 確かめ (TC-OUT-RUNTIME-DEPS): 各部品の依存の宣言と import が runtime の標準の外を持たない事を test が source から読んで確かめる。
- 利用する側がやる事: `./scripts/sync-outside.sh next next/v0.1.0` (Next.js)・`angular angular/v0.1.0` (Angular)・`flutter flutter/v0.1.0` (Flutter) で取り込む。`ts/` の `@aimglow/outside` を参照していた所は `@aimglow/outside-next` か `@aimglow/outside-angular` へ。Angular の DI の token は adapters 層に置く。Dart の `package:http` を前提にした所は無い (口の形は同じ)。

## go/v0.8.0・lint-go/v0.2.0・docs/v0.7.0 (2026-11-24)

- go (0.x ゆえ 意味を変える変更も MINOR):
  - 消した: 口 Git (`NewGit`・`Set.Git`・`Base.Git`、mock の `outsidemock.NewGit`・`GitValues`・`Pair`)。特定ツールの名前の口は outside に置かない (REQ-OUT-NO-TOOL-NAME)。
  - 足した: 口 SysInfo (`Hostname() (string, error)`・`HomeDir() (string, error)`・`Pid() int`・`IsTTY() bool`。real = `outside.NewSysInfo()`、mock = `outsidemock.NewSysInfo(outsidemock.SysInfoValues{...})` = 渡していない Hostname・HomeDir は誤り・Pid 0・IsTTY false)。
  - 足した: 口 IdGen (`NewID() string`。real = `outside.NewIdGen()` = crypto/rand の UUID v4、mock = `outsidemock.NewIdGen()` = id-0001 から呼んだ順・並行に呼んでも安全)。`Set` と `Base` に `SysInfo`・`IdGen`。
  - 変えた: RunTool の `requires_git_worktree` は git の program を起こさず 宣言の dir から上へ `.git` (dir でも file でも) を探す (PATH に git が無くても同じ結果)。`RunToolWith` は `Base.Worktree func() (string, error)` で確かめる (nil か誤りなら『git の木』が足りないと名乗り exit 3)。
  - そのまま: Proc の `Cmd.Stdin`。依存は 標準と BurntSushi/toml だけ。
- lint-go: 禁止を足した。`os.Hostname`・`os.Getpid`・`os.Getppid`・`os.Getwd`・`os.UserHomeDir`・`os.UserConfigDir`・`os.UserCacheDir` (→ SysInfo)、`math/rand`・`math/rand/v2`・`crypto/rand` の全て (→ IdGen。`pkg` で import path に照らす = 名前だけ rand の自作 package は落とさない)。除外 (exclude-rules) は lint-go に入れない。
- docs: enforcement.md §3 を lint-go の golangci.yml を正本として指す形にし 除外だけを project 側に置く例 (golangci 2.x) にした。architecture.md・門番規約・outside-spec.md の口と依存の範囲を 実物 (next・angular・flutter の分割、REQ-OUT-RUNTIME-DEPS) に合わせた。
- 利用する側がやる事:
  - go: Git を使っていた所は 各 project の adapters 層 `libs/platform/vcs-git-go` (interface / real / mock) へ移し git は `Proc` で起こす (outside.toml の programs に git を宣言する)。`outsidemock.NewGit` を使う test は その adapters の mock に替える。`Set`・`Base` を自前で組む所は `SysInfo`・`IdGen` を足す。`Base` で `requires_git_worktree` を使う所は `Base.Worktree` を渡す。
  - lint-go: 上げると 今まで通っていた code が落ちうる。先に go を v0.8.0 へ上げ、os.Hostname 等は SysInfo、乱数は IdGen を通す。入口の main.go・adapter_real.go は project 側の除外 (enforcement.md §3) に在る事を確かめる。
  - docs: docs/v0.7.0 を取り込む。

## scripts (2026-11-24)

- scripts/sync-outside.sh: 置き場の入れ替えで 前の写しを失わない。新しい写しを用意し終えてから名前を付け替え、入れる mv が失敗したら 前の写しを戻して名乗る (戻せなければ 一時の dir を消さず その場所を名乗る)。kifune #244 の審査の指摘。
- bash のまま置く理由 = 部品を repo へ入れる最初の口ゆえ 部品の無い repo で動く必要がある・設定の file を読まない (design.outside.yaml の consume.why_script)。
- 利用する側がやる事: outside の main の scripts/sync-outside.sh を写し直す (部品の版は変わらない)。

## go/v0.9.0 (2026-11-25)

足した口 (各 project の本体の code が直に呼んでいた物の受け先):
- Clock: `NewTimer(d) Timer` (`C()`・`Stop() bool`・`Reset(d) bool`)・`NewTicker(d) Ticker` (`C()`・`Stop()`)・`After(d)`。real は time を包む。mock は Advance・Sleep で 期限を過ぎた物を 期限の順 (同じ期限は掛けた順) に発火し その期限の時刻を送る (buffer 1・満ちていれば落とす = time と同じ。実時間を待たない)。経過 (Since・Until) は `Now()` から引く (口に足さない)。
- FS: `Open` (io.ReadCloser で stream に読む)・`AppendFile` (無ければ作り 末尾に足す)・`MkdirAll`・`Lstat` (`FileInfo.IsSymlink` を足した)・`Rename` (両方の path が根の中。移し先の file は置き換え、dir・根は誤り)・`RemoveAll` (根は誤り・無い path は nil)。real は os.Root の上 (根の外を指す symlink は止まる)。mock FS も同じ誤りを返す。`IOFS(FS)` は FS.Open で読む。
- Proc: `LookPath(name)`。宣言した program だけ (無い名前は ErrUndeclaredProgram、実行 file が無ければ exec.ErrNotFound)。mock は `outsidemock.NewProc(...).WithPaths(map[string]string{...})`。
- RunTool の Set (limitFS・limitProc) も 足した method を宣言の範囲に絞る。
- 足さない: Env の全部の一覧 (Environ)。宣言した名前だけを読ませる絞りを迂回させないため。子 process の環境は Proc (親の環境 + Cmd.Env)。

利用する側がやる事: outside.FS・Clock・Proc を自前で実装している型は 足した method を実装する (outside の mock を使っていれば不要)。`time.NewTimer`・`time.NewTicker`・`time.After`・`os.Open`・`os.OpenFile(O_APPEND)`・`os.MkdirAll`・`os.Lstat`・`os.Rename`・`os.RemoveAll`・`exec.LookPath` を直に呼ぶ所は Set の Clock・FS・Proc へ移す。`time.Since(t)` は `clock.Now().Sub(t)`。

## go/v0.10.0・lint-go/v0.3.0・docs/v0.8.0 (2026-11-25)

- go: 口 Random (`Read(p []byte) (int, error)` = io.Reader と同じ形。crypto の API へ そのまま渡せる) を足した。real = `outside.NewRandom()` (crypto/rand)。mock = `outsidemock.NewRandom(seed)` (同じ種・同じ呼び順なら同じ byte 列。分けて読んでも続けて読んでも同じ列。読んだ長さを記録。`WithErr(err)` で誤りを返させる)。`Set`・`Base` に `Random` (宣言で絞らない)。
- lint-go: crypto/rand は `Read`・`Reader`・`Text`・`Prime` だけを落とす (→ Random)。`rand.Int` は 読み手を受けるので Random を渡せば通る (今まで落ちていた形を通すだけ = 赤を増やさない)。math/rand・math/rand/v2 は 今までどおり全て落とす (→ IdGen)。
- docs: enforcement.md §3・app-rules.md・non-deterministic.md の 乱数の受け先を IdGen と Random に分けて書いた。
- 注意 (Go 1.26): `crypto/ecdh` の `GenerateKey`・`crypto/rand.Prime` 等の鍵の生成は 渡した読み手を無視し 常に安全な乱数を使う (GODEBUG=cryptocustomrand=1 の時だけ使う)。mock の Random を渡しても 鍵は決まらない。鍵を test で決めたい処理は Random で読んだ byte から作る (例 `curve.NewPrivateKey(b)`、X25519 は 32 byte)。
- 利用する側がやる事: go を v0.10.0・lint-go を v0.3.0 に上げ、crypto/rand.Read・Reader を Set.Random へ、rand.Int(crand.Reader, max) を rand.Int(set.Random, max) へ移す。`Set`・`Base` を自前で組む所は Random を足す。

## next/v0.2.0・angular/v0.2.0・flutter/v0.2.0 (2026-11-25)

- 足した: 口 Random (`read(buf)` = 渡した byte 列 (TS = Uint8Array、Dart = Uint8List) を全部埋める。長さは呼び手が決める = trace-id 16 byte・span-id 8 byte 等)。
  - real: TS = `createRealRandom()` (crypto.getRandomValues。65536 byte を超える buf は分けて埋める。crypto が無ければ名乗って throw)、Dart = `RealRandom()` (Random.secure)。
  - mock: TS = `createMockRandom(seed)`、Dart = `MockRandom(seed)`・`MockRandom.text(seed)`。種と呼び順で決まる列 (分けて読んでも続けて読んでも同じ。3 部品で同じ種から同じ列)。`calls` = 読んだ長さの順。`withErr(err)` で以後の read が投げる (undefined・null で戻る)。
  - set: `OutsideSet` に `random`。TS の `createMockSet` の options に `seed` (既定 `DEFAULT_MOCK_RANDOM_SEED`)。
- 利用する側がやる事: `createRealSet`・`createMockSet`・`OutsideSet.real` を使う所は 何もしなくてよい。set を自分で組む所は `random` を足す (Dart の `OutsideSet(...)` は `random:` が必須)。乱数の byte を作る code は crypto を直に呼ばず `set.random.read(buf)`。Dart で `dart:math` と `package:outside/outside.dart` を両方 取り込む file は `Random` の名が衝突する = `import 'dart:math' as math;` か `hide Random`。
## go/v0.11.0・lint-go/v0.4.0 (2026-11-25)

- go: FS に `Symlink(target, link)`・`Readlink(link)`。在る symlink は 同じ dir に一時の名前で作ってから付け替える (途中で link が無い時を作らない)。link が file・dir なら誤り、親の dir が無ければ fs.ErrNotExist。根の外を指す target も 作るだけなら通す (辿ると誤り)。mock の FS も symlink の節を持ち 根の中に解ける target だけを辿る (Lstat・Remove・RemoveAll・Rename・Readlink は link 自身)。
- go: Proc に `Cmd.KillGroup`・`Cmd.KillGrace` (0 なら 5s)・`Result.Killed`。KillGroup の子は 新しい process group で起き ctx の終わりで group (孫まで) へ SIGTERM、猶予の後に SIGKILL。ctx の終わりで止めた時は KillGroup に依らず `Killed = true` で 誤りは ctx の誤りを包む (`errors.Is(err, context.Canceled)` 等で判る)。unix でない OS の KillGroup は誤り。子が自分で終えたのに孫が pipe を握って残る時は 猶予の後に exec.ErrWaitDelay を包む誤り (Killed = false)。mock は `outsidemock.NewProc(...).WithFunc(name, func(ctx, cmd) (outside.Result, error))` で ctx を受ける子を表せ Cmds() で KillGroup・KillGrace を読める。
- lint-go: `os.Symlink`・`os.Readlink`・`os.Link` を落とす (→ FS)。今まで通っていた code が落ちうる。
- 利用する側がやる事: outside.FS を自前で実装している型は Symlink・Readlink を足す。ctx の誤りを `==` で比べる所は `errors.Is` へ。孫まで止めたい子は `Cmd{KillGroup: true, KillGrace: ...}`。lint-go/v0.4.0 は go/v0.11.0 の後に上げる (symlink を FS へ移してから)。

## lint-platform/v0.2.0・docs/v0.9.0 (2026-11-25)

- lint-platform: 検査 `tests` を足した (`go -C libs/outside/lint-platform run . tests --repo ../../..`)。test-classification.md §4 (本物の外部に触れる test は outside と adapters の中だけ) を機械で止める。置いてよい場所 (`libs/platform/**` と `outside-platform.toml` の `adapter_dirs`) の外の test について:
  - integration の印 (Go の `//go:build integration`・TS の `*.integration.spec.*`・Dart の `@Tags(['integration'])`) を持てば 落とす。
  - 印に依らず 本物の口を作る物 (outside の `New*`・`RunTool`・`createReal*`・`Real*(…)`・`OutsideSet.real`、adapters の `adapter_real.go`・`src/real.ts`・`adapter_real.dart` が公開する名前) を使えば 行つきで落とす。mock だけの test は通す。
  - exit 0 / 1 / 3 (判定不能 = 宣言か file が読めない)。kifune #244 の頼み。
- lint-platform: `outside-platform.toml` に `adapter_dirs` を書ける (check・scaffold・tests が同じ宣言を読む)。`.`・空・絶対 path・根の外は 判定不能。前の版の lint-platform は adapter_dirs を知らない key として 判定不能にする = 宣言を書くのは v0.2.0 を取り込んでから。
- docs: enforcement.md §4.2 に 検査と段の宣言の形を足した。
- 利用する側がやる事: lint-platform を v0.2.0 に上げ、push の前の検査に段を 1 つ宣言する (run と reads = enforcement.md §4.2)。libs/platform 以外に adapter の dir が在れば adapter_dirs に書く。違反は 本物の外部に触れる test を libs/platform/<lib> か 宣言した dir へ移すか mock だけで書き直す。

## lint-platform/v0.3.0・docs/v0.10.0 (2026-11-25)

- lint-platform: 共通の機能の語に `mail`・`push`・`storage`・`secret`・`pdf`・`trace` を足した (業務を含まない技術の語。業務の語 (例 inventory) は 共通に入れず 各 project の outside-platform.toml に宣言する = 門番規約 §1-2)。語を足すだけ = 今まで通っていた名前は そのまま通る。
- 決め (amatelas #1399 の問い):
  - runtime の語は 部品と 1 対 1 のまま。Node で動く TypeScript は Next.js でなくても `next` (Node だけで動く lib も `-next`)。`node` は足さない。
  - adapters 層に置くのは real が外 (通信・file・子 process・機体の値) を触る lib だけ。外を触らない部品 (形式の変換・計算・集計) は 業務の側の lib に置く (mock を作らず そのまま test する)。触る部分と触らない部分を持つ物は 触る部分だけを切り出す (adapters.md §0)。
- docs: architecture.md・adapters.md の lib の名前の例を lint-platform の規則に通る形 (db-postgres-go・vcs-git-go・container-podman-go・authn-cookie-next 等) に直した (規則の正本は rules.go)。adapters.md §0 に 上の 2 つの決めを足した。
- 利用する側がやる事: lint-platform を v0.3.0 に上げると 6 つの語を outside-platform.toml から外せる (宣言に残しても誤りではない)。docs は docs/v0.10.0。

## docs/v0.10.1 (2026-11-25)

- docs: enforcement.md・non-deterministic.md に残っていた 古い lib の名前 (adapters/auth-cookie・adapters/llm-gateway) を 規則に通る形の例へ直した (文の直しだけ)。

## docs/v0.11.0 (2026-11-25)

- docs (enforcement.md §4.1・§4.2): lint-platform の撃ち方を 直した。repo の根で `GOWORK=off go -C libs/outside/lint-platform build -o ../../../.work/bin/lint-platform .` で道具を作り `.work/bin/lint-platform check|tests|scaffold …` で撃つ。
  - 理由 1: repo の根に go.work を持つ project では `go -C libs/outside/lint-platform run .` が build できない (go.work が その dir を包まない。kifune の実測)。`GOWORK=off` で lint-platform 自身の module と vendor で build する。
  - 理由 2: `go run` は 道具の exit 3 (判定不能) を exit 1 に潰す (門番の実測) = 判定不能が違反に見える。build した道具は 0・1・3 をそのまま返す。
- 利用する側がやる事: push の前の段の run を 新しい形に替える (lint-platform の版は変わらない)。`.work/` を .gitignore に入れる。別の撃ち方 (go.mod の tool 等) を取るなら 判定不能の宣言で exit 3 が返る事を 1 度確かめる。

## go/v0.12.0 (2026-11-25)

- go: Proc の `Cmd.Unset []string` を足した (子へ渡さない 親の環境変数の名)。子の環境変数 = 親の環境変数から Unset の名を外し Env を足した物 (Unset を先に当てる = Env で同じ名を足せば Env が効く)。外の program の向き先を変える変数を 子へ継がせない時に使う。mock は Unset を Cmds() に記録する (親の環境変数は読まない)。kifune の頼み。
- 利用する側がやる事: 足すだけ (Cmd に field が増えた。Cmd を位置で組む所は無いはず)。継いだ変数を外したい所は Unset に名を書く。

## next/v0.3.0 (2026-11-25)

- 足した (next だけ。angular・flutter は持たない): Node の口 FS と Proc。名前と意味は go の FS・Proc に揃えた (amatelas の頼み)。
  - FS: `readFile` (Uint8Array)・`writeFile` (Uint8Array か string、親の dir を作る)・`readDir` ({name, isDir} の名前の順)・`stat` ({name, size, isDir})・`remove` (file か空の dir)・`mkdirAll`。path は 宣言した根からの相対。根の外は `EOUTSIDEROOT`、無い path は `ENOENT` (stat も)。real = `createRealFS(root)` (root は絶対 path)、mock = `createMockFS(tree)` (相対 path → 中身、空の dir は末尾 /)。Node には os.Root に当たる口が無いので 確かめてから操作するまでの間の symlink の差し替えは防げない (go の FS より弱い)。
  - Proc: `run({name, args, dir?, env?, unset?, stdin?, signal?})` → `{exitCode, stdout, stderr}`。0 以外の exit は 結果で返る (reject しない)。宣言に無い名前は `EUNDECLARED`。shell を通さない。abort は `ABORT_ERR`。real = `createRealProc(programs)` (path が空の名前は 子の環境変数の PATH から探す)、mock = `createMockProc(programs)` (calls に name・args・dir・env・unset・stdin)。
  - set: `OutsideSet` に `fs`・`proc`。`createRealSet` の options に `fsRoot`・`programs`、`createMockSet` に `tree`・`programs`。宣言しなければ 使った時に `ENOROOT`・`EUNDECLARED` で reject = 今の呼び手は壊れない。
- 利用する側がやる事: `./scripts/sync-outside.sh next next/v0.3.0`。node:fs・node:child_process を直に触る所は `set.fs`・`set.proc` へ (real は `createRealSet({ fsRoot, programs })`、test は `createMockSet({ startMs, tree, programs })`)。`OutsideSet` を手で組む所は `fs`・`proc` を足す。誤りは `code` で分け 子の結果は `exitCode` を見る。

## next/v0.3.1・angular/v0.2.1 (2026-11-25)

- next (直し): src/index.ts・src/mock/index.ts の値の相対 import に 拡張子 (.ts) を付けた。Node が .ts を直に読む形 (型の除去、Node 24 以降の既定) で ERR_MODULE_NOT_FOUND になっていた (next/v0.3.0 で src/rule.ts を分けた時から。amatelas の名指し)。tsconfig に allowImportingTsExtensions (noEmit と組)。口の形は変えない。
- next・angular: test に『node で src/index.ts と src/mock/index.ts を直に import できる』を足した (直す前の形で赤くなる事を確かめた)。angular は 今の形で読める = test を足しただけ。
- 利用する側がやる事: next を v0.3.1 に上げる (node で直に読む project は 必ず)。angular は 上げなくてよい (振る舞いは同じ)。

## go/v0.13.0 (2026-11-25)

- go: `outside.NewPrivateFS(root)` を足した。この FS が作る file は 0600・dir は 0700 (NewFS は 今までどおり 0644・0755)。umask に依らず決めた権限で作る (作れた時だけ 開いた file / 作った dir に chmod)。既に在る file への WriteFile・AppendFile は 権限を変えない。呼び出しごとに権限を渡す口は持たない (渡し忘れで秘密が 0644 で書かれる形を作らない)。mock = `outsidemock.NewPrivateFS(tree)` (同じ木を別の権限で触る `PrivateView()`・`DefaultView()` も)。ccark #9969 の頼み (秘密を置く台帳を FS へ載せる)。
- go: `FileInfo.Mode` (権限の bit) を足した。real の Stat・Lstat は 実の権限、mock は 記録した権限 (既定 file 0644・dir 0755)。Lstat が見た symlink は 0。`IOFS(FS)` の Mode も これを返す。
- 利用する側がやる事: FileInfo を struct の値で比べる test は Mode を足すか 比べる field を絞る。FileInfo を位置で並べて作る code は直す。秘密 (鍵・台帳) は NewPrivateFS で開く。0644 で作った既存の file は 権限が変わらない = private に移すなら作り直す。umask を前提にした処理は見直す。

## go/v0.13.1 (2026-11-25)

- go (test の直しだけ): TC-OUT-CLOCK-TIMER の real の test が 負荷の下で時々落ちた。Reset の後に測った時刻を 新しい期限の下限にしていたため (Reset から Now までの間だけ 下限が先へずれる)。下限を Reset の前に測る形にした (-race で 30 回続けて通る)。口と振る舞いは変えない。
- 利用する側がやる事: 無い (部品の test は取り込まない)。

## go/v0.13.2 (2026-11-25)

- go (直し): go/v0.13.0・v0.13.1 の go/iofs.go が gofmt していない形だった (doc の comment の前の空行。門番が v0.13.0 で IOFS の Mode を直した時に gofmt を回さずに出した)。取り込んだ project の push 前の gofmt の段で落ちる (daikokuten の名指し)。gofmt した。口と振る舞いは変えない。
- scripts/release.sh: go・lint-go・lint-platform は gofmt していない file (vendor を除く) が在れば tag を打たずに止まる (写しは project で直せないため)。scripts/test-scripts.sh に その確かめ (止め方を外すと赤くなる事も確かめた)。
- 利用する側がやる事: go/v0.13.0・v0.13.1 を取り込んだ project は ./scripts/sync-outside.sh go go/v0.13.2。

## go/v0.14.0 (2026-11-26)

- go: SysInfo に `Getwd()`・`ConfigDir()`・`CacheDir()` (どれも `(string, error)`、引けなければ・空なら 誤り) と `Ppid() int` を足した。lint-go が『SysInfo を通す』で落とす呼び出し (os.Getwd・Getppid・UserConfigDir・UserCacheDir) に 受け先が無かったため (ccark #9970 の名指しは Getwd。同じ食い違いの残り 3 つも足した)。mock = `SysInfoValues` の `Getwd`・`ConfigDir`・`CacheDir`・`Ppid` (空なら 誤り・Ppid は 0)。
- 利用する側がやる事: SysInfo を自前で実装している型は 足した 4 method を実装する (outside の real と mock だけなら 不要)。os.Getwd 等を直に呼ぶ所は Set.SysInfo へ。

## go/v0.15.0 (2026-11-26)

- go: `outside.NewReadOnlyFS(root)` を足した。この FS が作る file は 0444・dir は 0755 (完了の印など 一度書いたら上書きさせない物)。権限を呼び出しごとに渡す口・Chmod は持たない (NewPrivateFS と同じく 作る時に決める)。ccark #9970 の頼み。
- go: 持ち主の書く bit が無い 既に在る file への WriteFile・AppendFile は fs.ErrPermission (real は OS が止める。mock も同じ誤りを返すようにした = どの作り方の FS から書いても同じ)。mock = `outsidemock.NewReadOnlyFS(tree)`・`ReadOnlyView()`。
- 利用する側がやる事: os.WriteFile(path, b, 0o444) は NewReadOnlyFS の FS の WriteFile へ。mock で 0444 の file を上書きしていた test は fs.ErrPermission になる (real と同じ)。

## go/v0.16.0 (2026-11-26)

- go: Proc の `Cmd.StdoutLimit int` と `Result.StdoutTruncated bool` を足した。StdoutLimit が 0 より大きければ Stdout は 先頭の StdoutLimit bytes まで。超えた分は 読み捨てる (子は止めず 終わるまで待つ = ExitCode は子の物のまま。止める形は ExitCode が signal の物に変わり 止める時と子が終える時が競るので 取らない)。memory は 上限までに収まる。0 は 上限なし。負は 子を起こさず誤り。mock も同じ上限を当てる。ccark #9969 の頼み (巨大な blob の先頭だけを読む)。
- 利用する側がやる事: 足すだけ。巨大な出力の先頭だけを読む所は StdoutLimit を書き 切れたかは StdoutTruncated で見る。

## docs/v0.12.0 (2026-11-26)

- docs: operations.md に §7『取り込みの教訓』を足した (取り込みを済ませた project の完了の証跡から一般化。口の組を固めて 1.0.0 にしてから取り込む・docs と実物の一致を test で止める・push と審査は区切りで 1 回・段を足す前の 3 問・合流後の木で回す段・置き場を審査役に結ぶ・差し戻しの型・合格の確かめ)。
- docs: §6 の 5 (最終の確かめ) を実測に合わせた: 1 回目に回る段は 組込の go test だけで その中で実行される package は 0、2 回目は 回った段 0。
- 利用する側がやる事: docs/v0.12.0 を取り込む。§6 の 5 の確かめ方が変わった。

## lint-platform/v0.4.0・docs/v0.13.0 (2026-11-26)

- lint-platform: 宣言 `platform_dir` (outside-platform.toml) を足した。adapters の置き場を決める: 書かない = `libs/platform` (今の振る舞いのまま) / `""` = 置き場を持たない (`adapter_dirs` だけで決める) / path = その dir (`.`・根の外・絶対 path は 判定不能)。repo で `libs/platform` が adapters でない用途の時に使う。
  - tests: 置き場 = platform_dir の下 と adapter_dirs。
  - check・scaffold: `--root` を省けば platform_dir を使う (repo の根で撃つ)。宣言と違う `--root` は 判定不能 (3)。`""` の check は 命名の検査をせず 名乗って 0、`""` の scaffold は `--root` が要る (3)。
  - 前の版の lint-platform は platform_dir を知らない key として 判定不能にする = 宣言は v0.4.0 を取り込んでから。
- docs/v0.13.0 は 中身が docs/v0.12.0 と同じ (門番の手順の誤りで docs の直しが入らないまま出た)。直しは docs/v0.13.1。
- 利用する側がやる事: 足すだけ (宣言を書かなければ 今のまま)。libs/platform を adapters に使わない repo は platform_dir = "" と adapter_dirs を書き、check の段の `--root` を省く。

## docs/v0.13.1 (2026-11-26)

- docs: enforcement.md §4.1・§4.2 に platform_dir (adapters の置き場の宣言) を書いた。設計書の lint.platform.tests と テスト仕様 TC-OUT-LINT-PLATFORM-PLATFORM-DIR も同じ形に。
- 利用する側がやる事: docs/v0.13.0 を取り込んだ project は docs/v0.13.1 へ (v0.13.0 は v0.12.0 と同じ中身)。


## docs/v0.14.0 (2026-11-26)

- docs: operations.md §6 の 1 に 設計の repo と実装の repo に分かれた product の形を足した (docs の部品は設計の repo に置き --check を回し、実装の repo の CLAUDE.md から必読として指し、code の部品は実装の repo に置く)。yaoyorozu の問い。
- 利用する側がやる事: docs/v0.14.0 を取り込む。分かれた repo の product は この形で §6 の 1 を満たす。

## lint-platform/v0.5.0・docs/v0.15.0 (2026-11-26)

- lint-platform: platform_dir = "" の check は adapter_dirs の各 dir の直下を adapters の置き場として 命名 (`<機能>-<依存先>-<runtime>`) と 3 file の検査を当て 重い結末 (3 > 1 > 0) を返す (adapter_dirs が無ければ 今のとおり名乗って 0)。置き場を adapter_dirs だけで宣言した repo でも 置き場の検査が効く。yaoyorozu の頼み。
- lint-platform: 宣言の置き場 (platform_dir・adapter_dirs) は 宣言の file (repo の根に置く) の dir を基準に読む (--root を省いた check・scaffold が 撃つ場所に依らない)。
- platform_dir を宣言した repo の振る舞いは変えない (adapter_dirs は check しない)。
- docs: enforcement.md §4.1 に上の形を書いた。
- 利用する側がやる事: platform_dir = "" の repo は adapter_dirs の各 dir の直下が 命名と 3 file の規則に合う事を確かめる (合わなければ check が 1 になる)。


## go/v0.17.0 (2026-12-02)

- go: package `github.com/aimglow/outside/go/sshcert` を足した。SSH の user 証明書 (ssh-ed25519-cert-v01@openssh.com) を 標準の crypto/ed25519 だけで 署名し 読む (golang.org/x/crypto を持たない)。ccark #10152 の頼み。
  - `SignUserCert(ca ed25519.PrivateKey, pub []byte, opt Options, rnd io.Reader) ([]byte, error)`: pub (authorized_keys の 1 行) に user 証明書を署名し authorized_keys の 1 行 (comment と改行なし) で返す。時刻 (ValidAfter・ValidBefore) と Serial は 呼び手が渡す (時計を読まない)。nonce は rnd から 32 byte 読む = 口の Random を渡す (mock の Random なら 出力の byte が決まる)。Principals は 1 つ以上・期間は 両方必須 (無期限は作らない)。CriticalOptions は force-command・source-address・verify-required だけ。Extensions は 書いた物だけ (既定は 空)。
  - `ParseCert(line []byte) (Cert, error)`: 中の CA の鍵で署名を確かめ KeyID・Principals・ValidAfter・ValidBefore (ValidForever)・Serial・CriticalOptions・Extensions・Key・CAKey を返す。時刻の範囲と CA を信じてよいかは 呼び手が確かめる (CAKey を 自分の CA の公開鍵と比べる)。
  - `PublicKeyLine(pub ed25519.PublicKey) []byte`: CA の公開鍵を TrustedUserCAKeys に置く 1 行にする。
  - 誤りは ErrInvalidOptions・ErrMalformed・ErrUnsupportedKeyType・ErrNotUserCert・ErrBadSignature・ErrInvalidCAKey・ErrRandom (errors.Is で引く)。誤りの文に 鍵・証明書・principal・key id・option の値を載せない。
  - 確かめ: 同じ入力と同じ nonce なら ssh-keygen -s の証明書と byte で一致する (testdata は ssh-keygen が出した物。TC-OUT-SSHCERT-OPENSSH)。
- 利用する側がやる事: 足すだけ。CA の秘密鍵は arksec の seed から `ed25519.NewKeyFromSeed` で作って渡す。

## go/v0.18.0 (2026-12-04)

- go: Env に `Set(name, value string) error`・`Unset(name string) error` を足した。この process の環境変数を置く・外す (以後の Lookup と 以後に起こす子 process に効く。process 全体に効く)。名前が空・= か NUL を含む・値が NUL を含む時は 誤り (置かない。誤りの文に 値を載せない)。無い名前の Unset は 誤りでない。元へ戻す時は 先に Lookup で値と在るかを読み Set か Unset で戻す。ccark #9970 の頼み。
  - RunTool の渡す Env は 宣言 (env) に在る名前だけを置き・外せる。宣言に無い名前は `ErrUndeclaredEnv` (置かない・外さない)。
  - mock = `outsidemock.NewEnv` の表を書き換える (機体の環境変数は 読まず 変えない)。記録 (Calls) には 名前だけを載せる。
  - 全部の一覧 (os.Environ 相当) は 足さない (設計の Env の rule = 宣言した名前だけを読ませる絞りを迂回させない)。子へ渡す環境の組み替えは 一覧を読まず Lookup で要る名前を読み Cmd.Env・Cmd.Unset で渡す。
- go: Cmd に `Stdout`・`Stderr` (io.Writer) を足した。在れば 子の その出力は 出た順に writer へ流れ Result の Stdout・Stderr は 空。Run は 子が終わり 出力を渡し終えてから戻る (読みながら待つ時は Run を goroutine で呼び io.Pipe 等の先を読む)。writer の誤りは Run の誤り。同じ writer を両方に渡せば その Write を 同時に 2 つ呼ばない。Stdout と StdoutLimit (0 より大) の組は 誤り (子を起こさない)。mock は 決めた結果の Stdout・Stderr を writer へ書き Result では 空にする (real と同じ形)。ccark #9970 の頼み。
- go: SysInfo に `Executable() (string, error)` を足した (この process の実行 file の path。引けなければ 誤り)。この process 自身を子として起こす時は この path を `NewProc` の宣言 (名前 → path) に渡す。mock = `SysInfoValues.Executable` (空なら 誤り)。ccark #9970 の頼み。
- 利用する側がやる事: Env・SysInfo を自前で実装している型は 足した method を実装する (outside の real と mock だけなら 不要)。os.Setenv・os.Unsetenv は Set.Env の Set・Unset へ、os.Executable は Set.SysInfo.Executable へ。子の出力を cmd.StdoutPipe で読んでいた所は Cmd.Stdout に io.Pipe の書き手を渡す。

## go/v0.19.0 (2026-12-09)

- go/sshcert: `MarshalPrivateKey(priv ed25519.PrivateKey, comment string, rnd io.Reader) ([]byte, error)` を足した。秘密鍵を 暗号化しない OpenSSH の秘密鍵の file の中身 (PROTOCOL.key。cipher none・kdf none。BEGIN と END の行・base64 を 70 字ごとに改行) で返す。ssh(1) の -i にそのまま渡せる。ccark #10152 の頼み。
  - checkint は rnd から 4 byte 読む = 口の Random を渡す (mock の Random なら 出力の byte が決まる)。読めなければ ErrRandom。
  - 長さの違う鍵・seed と公開鍵の部分が合わない鍵は `ErrInvalidPrivateKey` (足した誤り)。誤りの文に 鍵と comment を載せない。
  - file は書かない。置き場と権限は 呼び手が 秘密を置く FS (NewPrivateFS = 0600) で決める。
  - 確かめ: 同じ鍵・comment・checkint なら ssh-keygen -p が書き直した file と byte で一致し、ssh-keygen -y が読んで PublicKeyLine と comment の行を出す (TC-OUT-SSHCERT-PRIVKEY。testdata は checkint と sha256 と -y の行だけ = 秘密鍵の file を repo に置かない)。
- go/sshcert: ErrRandom の文を「乱数 (nonce・checkint) を読めない」にした (errors.Is の当たり方は変えない)。
- 利用する側がやる事: 足すだけ。

## go/v0.20.0・lint-go/v0.5.0・docs/v0.16.0 (2026-12-10)

- go: 口 `StopSignal` を足した (`Set.StopSignal`・`Base.StopSignal`)。process へ届く 止める頼みの signal (SIGTERM と SIGINT) を受ける。ccark #10237 の頼み。
  - `Watch(parent context.Context) (ctx context.Context, stop func())`: 受けている間 (Watch から stop まで) は SIGTERM・SIGINT で process が終わらない。ctx は signal を受けた時・parent が終わった時・stop を呼んだ時に終わる (標準の signal.NotifyContext と同じ)。
  - signal で終わった ctx の `context.Cause` は `ErrStopRequested` に errors.Is で当たり 文に signal の名 (terminated・interrupt) を含む。stop で終わった ctx の Cause は context.Canceled。parent で終わった ctx の Cause は parent の Cause。
  - stop は 受けるのをやめ (以後は 既定の終わり方に戻る) ctx を終える。2 度呼んでも 誤りでない。呼び手は stop を必ず呼ぶ (defer)。
  - real = `outside.NewStopSignal()` (RunTool の Set にも入る)。mock = `outsidemock.NewStopSignal()`: `Send(sig)` は その時に受けている Watch の ctx を 全部 終えてから戻る (同期。実の signal と時刻を使わない)。SIGTERM と SIGINT の外は 何も終えない。Calls = Watch・Send <signal の名>・Stop。
- lint-go: os/signal の `signal.Notify`・`signal.NotifyContext`・`signal.Ignore`・`signal.Reset` を落とす (outside の StopSignal を通す)。`signal.Stop` は 通す。
- docs: app-rules の外部境界の表に 止める頼みの signal の行を足した。
- 利用する側がやる事:
  - go/v0.20.0 を先に取り込み、os/signal で受けている所を `Set.StopSignal.Watch` へ移してから lint-go/v0.5.0 を取り込む (先に lint-go を上げると 今の os/signal の呼び出しが赤になる)。
  - Set を自前で組む main は `StopSignal: outside.NewStopSignal()` を足す。RunToolWith に Base を渡す所は 要るなら `Base.StopSignal` を足す (無ければ Set.StopSignal は nil)。

## go/v0.20.1 (2026-12-10)

- go/sshcert: MarshalPrivateKey の PEM の見出しを 部品を繋いで組む形にした (出す byte は変えない)。写しの sshcert.go が 取り込む project の秘密の検出 (gitleaks の private-key 規則) に 鍵と誤って読まれていた。REQ-OUT-NO-SECRET-LOOKALIKE と その検査 TC-OUT-NO-SECRET-LOOKALIKE (写る file に gitleaks の private-key 規則が当たらない) を足した。yaoyorozu の頼み (UHS-1 の取り次ぎ)。
- 利用する側がやる事: go/v0.20.1 を写す。allowlist に sshcert.go を足していたら 外す。

## lint-platform/v0.6.0 (2026-12-11)

- lint-platform tests: go の command が package にしない dir (testdata・名が _ か . で始まる dir) の下の go の file (*.go・go.mod) を 読まない (go test が test として回さない物 = 陽性対照の例などの置き場)。読まなかった go の test の file の数を 出力に名乗る。TS と Dart の file は この決まりで外さない (__tests__ 等も test の置き場ゆえ)。yaoyorozu の頼み (UHS-1 の取り次ぎ、yaoyorozu#98)。
- lint-platform check: 置き場の直下の testdata と 名が _ で始まる dir を lib として数えない。数えなかった名は `数えない <置き場>/<名>` と 出力に名指す (違反にしない)。
- lint-platform tests: real_use が 本物の口と読む go の名前に NewStopSignal・NewPrivateFS・NewReadOnlyFS を足した (go/real.go の公開の関数と揃えた)。表と go/real.go を照らす test (TC-OUT-LINT-PLATFORM-REAL-LIST) を足した。
- 利用する側がやる事: lint-platform/v0.6.0 を写す。testdata に .go の例を置く回り道 (.go.example 等) は 戻してよい。置き場の外の test が outside.NewStopSignal・NewPrivateFS・NewReadOnlyFS を呼んでいれば 新しく名指される (本物の口ゆえ mock へ替えるか 置き場へ移す)。

## go/v0.21.0・lint-platform/v0.7.0 (2026-12-11)

- go: 実行 file を置く FS `NewExecFS(root)` を足した。作る file は 0755・dir は 0755 (umask に依らない。既に在る file の権限は変えない)。test が PATH や差込点に置く 偽の program の script 等。mock = `outsidemock.NewExecFS(tree)` と 同じ木を 0755 で作る `(*FS).ExecView()`。ccark #9970 の頼み。
  - 確かめ (TC-OUT-FS-EXEC): real と mock で 同じ Mode。real で書いた #!/bin/sh の script を Proc で起こせる。
- lint-platform: real_use が 本物の口と読む go の名前に NewExecFS を足した (go/real.go と照らす test が揃いを確かめる)。
- 利用する側がやる事: go/v0.21.0 と lint-platform/v0.7.0 を写す。outside.FS を返す口を自前で並べている所は 足すだけ。置き場の外の test が outside.NewExecFS を呼べば 本物の口として名指される (mock は outsidemock.NewExecFS)。

## go/v0.22.0 (2026-12-11)

- go: Proc に `Exec(cmd Cmd) error` を足した。この process を 宣言した program で置き換える (exec(2)。process の番号は変わらない)。argv = [実行 file の path, Args...]。ccark #9970 の頼み。
  - 環境変数は Run の子と同じ = 親の環境変数から Cmd.Unset を外し Cmd.Env を足した物 (親の環境を継がせる時に 環境の全体の一覧を読まない)。
  - 使う field は Name・Args・Env・Unset だけ。Dir・Stdin・StdoutLimit・KillGroup・KillGrace・Stdout・Stderr を渡すと 置き換えずに 誤り。成功すれば 戻らない。宣言に無い名前は ErrUndeclaredProgram。unix でない OS では 誤り。RunTool の Proc も 宣言の外を止める。
  - mock = `outsidemock.Proc.Exec` は 記録して (`Execs()` で読める) 置き換えた事として nil を返す。誤りの組は real と同じ。
- go: SysInfo.IsTTY の real を 端末の ioctl (isatty) で決める形にした。/dev/null と pipe は false、pty は true。端末の ioctl を持たない OS (darwin・BSD・linux の外) は 文字 device かで答える。
- 頼みのうち Env.Environ (環境の全体の一覧) は 足さない (設計の Env の rule = 宣言した名前だけを読ませる絞りを迂回させない)。親の環境を継がせる置き換えは 上の Exec の Env・Unset で書ける。
- 利用する側がやる事: outside.Proc を自前で実装している型は Exec を足す。syscall.Exec を直に呼んでいる所は Set.Proc.Exec へ。IsTTY が /dev/null で true を返す事に頼っていた所は 無いかを確かめる。

## go/v0.23.0・lint-platform/v0.8.0 (2026-12-11)

- go: Proc に `Start(cmd Cmd, out FS, path string) (pid int, err error)` を足した。子を 新しい session (setsid) で起こし 終わりを待たずに pid を返す (親が止まっても 子は残る)。ccark #9970 の頼み。
  - 子の標準入力は 無し (/dev/null)、標準出力と標準誤りは out の path の file の末尾へ足す (無ければ out の権限で作る)。out は real の FS (NewFS 等・RunTool の FS・Workdir の FS) に限る。path は out の根の中。
  - 使う field は Name・Args・Env・Unset・Dir (環境は Run と同じ組み方)。他の field は 誤り。子の終わりは 親の中で待って片付ける。宣言に無い名前は ErrUndeclaredProgram。unix でない OS では 誤り。
  - mock = `outsidemock.Proc.Start` は 記録して (`Starts()` = Cmd・Path・Pid) out の file を作り pid を 1001 から 呼んだ順に返す。
- go: 口 `Session` (`Set.Session`・`Base.Session`、real = `outside.NewSession()`、mock = `outsidemock.NewSession()`) を足した。`Detach(out FS, path string) error` は SIGHUP と SIGPIPE を無視し 標準入力を /dev/null に、標準出力と標準誤りを out の path の file の末尾に向け直す (process 全体・戻せない)。
  - 新しい session (setsid) は 作らない: process group の頭 (shell や tmux の pane から起こした command) では setsid が EPERM で失敗するため。新しい session の子は Proc.Start。mock は 記録して (`Detaches()`) file を作り nil。
- go: FileInfo に `ModTime time.Time` を足した (file の最終更新時刻。dir と Lstat の symlink は 零の時刻。IOFS の ModTime も同じ値)。mock は `WithClock(clock)` を渡すと 書いた時に その今 (無ければ 零の時刻)、`SetModTime(path, t)` で 古い file を宣言できる。Rename は 時刻を保つ。ccark #9970 の頼み。
- 頼みのうち SysInfo.TempDir は 足さない (REQ-OUT-WORKDIR = system の一時置き場を前提にしない。lint-go も os.TempDir を落とす)。作業場は Workdir、環境変数 TMPDIR の値が要るなら Env.Lookup。
- lint-platform: real_use が 本物の口と読む go の名前に NewSession を足した。
- 利用する側がやる事: outside.Proc・outside.FS の FileInfo を自前で扱う所は Start を足す・FileInfo の比べで ModTime を考える (== で比べている所は 時刻を外す)。go/v0.23.0 と lint-platform/v0.8.0 を一緒に写す。

## go/v0.24.0 (2026-12-12)

- go: FileInfo に `ID FileID` (`FileID{Dev, Ino uint64}`、比べられる値) を足した。実体の識別 = 同じ device の同じ inode なら 等しい。symlink を辿った Stat・相対 path・hard link・Rename・書き直しで 変わらない。別の根の FS の FileInfo とも比べられる (配置先の file が 動いている自分の実行 file かは SysInfo.Executable の dir を根にした FS の Stat と比べる)。ccark #9970 の頼み。
  - Lstat が見た symlink は symlink 自身の識別。unix でない OS は 零 = `FileID.Known()` が false = 同じかを決められない (判定不能として扱う)。
  - mock は file・dir・symlink を作った時に 新しい識別を配り (別の木とも重ならない)、Rename と書き直しで保つ。`(*FS).SetID(path, id)` で hard link を宣言する (中身は共有しない)。
- 利用する側がやる事: FileInfo を == で比べている所は ID と ModTime を外す (時刻と識別は 書くたび・木ごとに変わる)。

## go/v0.25.0 (2026-12-16)

- go: Cmd に `OnStart func(pid int)` と `BeforeKill func(pid int)` を足した (Run だけが使う)。ccark #10349 の頼み。
  - OnStart = 子を起こせた直後に 子の pid で 1 度呼ぶ (走行中の子の木を pid から測る)。起こせなかった時は 呼ばない。子の出力は その間も読み続ける。
  - BeforeKill = ctx が終わって 走行中の子を止める時 止める signal を送る前に 子の pid で 1 度呼ぶ (止める前に 子の木の様子を採り 止めた理由を記録する)。KillGroup の有無に依らない (KillGroup なら pid = group の番号)。Run が子を待ち終えた後は 呼ばない。Killed = true なら 呼ばれ終えている。
  - BeforeKill は OnStart が戻るまで待ち、別の goroutine で呼ばれ、戻るまで 子は止まらない (中の仕事は 呼び手が自分の期限で区切る)。KillGrace は 戻ってから数える。Exec・Start に渡すのは 誤り。
  - mock の Run の子の pid は 2001 から 起こした順 (Start の 1001 からの列とは別)。BeforeKill が在れば 関数の見る ctx は BeforeKill が戻ってから Run の ctx と同じ Cause で終わる。
- go: StopSignal に `WatchWithHangup(parent)` を足した。Watch と同じ形で SIGHUP (端末・ssh の切断) も受け、Cause の文は hangup を名乗る。ccark #10349 の頼み。
  - 受けている間は SIGHUP を無視していても (nohup・Session.Detach) 受ける。stop の後 SIGHUP の扱いは 呼ぶ前に戻す (無視していれば 無視に戻る。並べた分は 最後の stop で戻す)。
  - 受ける組を 呼び手が選ぶ形 (signal の一覧を渡す) は 足さない: 止める頼みでない signal を受ける口になるため。組は SIGINT・SIGTERM と SIGHUP までに決める。
  - mock の SIGHUP の Send は WatchWithHangup の ctx だけを終える。Calls に WatchWithHangup。
- 利用する側がやる事: outside.StopSignal を自前で満たす型が在れば WatchWithHangup を足す。

## go/v0.26.0 (2026-12-16)

- go: `StopSignalOf(err error) (os.Signal, bool)` を足した。err (context.Cause(ctx)・それを %w で包んだ誤り) が 止める頼みなら 受けた signal (SIGTERM・SIGINT・SIGHUP) と true、他は (nil, false)。どの signal で止まったかを 文を読まずに 型で引く。ccark #10349 の頼み。
  - Cause の文と errors.Is(cause, ErrStopRequested) は 変わらない。real と mock の Send で終えた ctx で 同じく引ける。
- 利用する側がやる事: Cause の文から signal の名を切り出している所は StopSignalOf へ替える。

## go/v0.27.0 (2026-12-16)

- go: Cmd に `StdinReader io.Reader` を足した (Run だけが使う)。子の標準入力へ 読んだ順に流し EOF で閉じる = 全体を memory に置かない (git archive の tar を io.Pipe で tar -x へ流す等)。ccark #10349 の頼み。
  - reader の誤り (EOF の外) は Run の誤りになる (Result は 子の物)。子が読まなくなった時の書けない誤りは 誤りにしない。
  - Run は 子が終わったら reader を待たずに戻る (読みかけの Read が 1 つ残る事はあるが その後は読まない。止まった書き手は 呼び手が pipe を CloseWithError で止める)。
  - Stdin と一緒は 誤り (子を起こさない)。Exec・Start に渡すのは 誤り。mock は Cmd の儘 宣言の関数へ渡る (関数が読む)。
- 利用する側がやる事: 大きい入力を Stdin へ []byte で載せている所は StdinReader へ替えられる。

## go/v0.28.0 (2026-12-17)

- go: Result に `Usage Usage` (`Usage{CPU time.Duration, PeakRSSKB int64, Known bool}`) を足した。子を待ち終えた時の OS の値 (子と 子が待ち終えた孫の分)。ccark #9978 の頼み。
  - CPU = user と system の CPU 時間の和。PeakRSSKB = 最大の常駐 memory を KiB に揃えた値 (darwin の ru_maxrss は byte ゆえ割る。linux・BSD は KiB の儘)。
  - ctx で止めた子 (KillGroup を含む) も 待ち終えた後の値。起こせなかった時と 測る口を持たない OS (darwin・linux・freebsd・netbsd・openbsd・dragonfly の外) は Known = false で 0 (測った 0 ではない)。
  - mock は 宣言の関数が返した Usage の儘 (決めなければ Known = false)。
- 利用する側がやる事: exec.Cmd の ProcessState.SysUsage を自前で読んでいる所は Result.Usage へ替える。Result を == や DeepEqual で比べている所は Usage を外す (実の子では 毎回変わる)。

## lint-ts/v0.1.1 (2026-12-23)

- lint-ts: `pnpm-lock.yaml` の cross-spawn (eslint が引く間接の依存) を 7.0.6 から 7.1.2 へ上げた。GHSA-ghv9-86vm-4v8m・GHSA-w3gc-668g-rf8f・GHSA-m6qr-m48x-3xhh (Windows での command と引数の injection) の直った版。
  - lint の規則・`eslint.config.js`・`package.json` は 変わらない。lock の他の package の版も 変わらない。
- 利用する側がやる事: `./scripts/sync-outside.sh lint-ts lint-ts/v0.1.1` で写しを替える。project の根の lock に cross-spawn 7.1.1 より前が在れば そちらは project で上げる。

## go/v0.29.0 (2026-12-23)

- go: Cmd に `NewSession bool` を足した (Run だけが使う)。true なら 子を 新しい session の頭 (setsid) で起こす = 子は 親の制御端末を継がず /dev/tty を開けない。ccark #10018 の頼み。
  - 入出力・終わりを待つ事・終了 code・ctx の終わりの扱いは false の時と同じ (切り離さない。切り離して起こすのは Start)。
  - KillGroup と一緒に使える (子の pid が group の番号)。NewSession だけなら ctx の終わりで 子だけを止める。
  - 端末からの signal (Ctrl-C の SIGINT・切断の SIGHUP) は 子に届かなくなる = 止めるのは ctx だけ。呼び手が StopSignal の Watch 等で ctx を終える。
  - unix でない OS では 誤り。Exec・Start に渡すのは 誤り。mock は `Cmds()` に残る。
- 利用する側がやる事: 今の code は 直さなくてよい (false = 今までの形)。端末へ直に問う program を 端末の無い形で走らせる所だけ true にする。

## go/v0.30.0 (2026-12-23)

- go: FS に `OverwriteAt(path string, off int64, data []byte) error` を足した。既に在る普通の file の途中を その場で上書きし fsync してから返す (pwrite)。file を 作らず・伸ばさず・切り詰めず、実体 (FileInfo.ID) と権限を変えない = 別の process が O_APPEND 等で開いたままの file を直せる。ccark #10018 の頼み。
  - 無い path は fs.ErrNotExist、書く bit の無い file は fs.ErrPermission、根の外は ErrOutsideRoot。dir・普通の file でない物 (named pipe 等)・off が負・off+len(data) が今の file 長を越える は 誤りで 1 byte も書かない。空の data は 同じ確かめの後 何も書かずに nil。
  - 確かめと書き込みは 1 つの操作ではない: 間に他の process が file を縮めれば 書いた所まで伸びうる (縮める相手が居る file は 呼び手が排他を取る)。途中の I/O の誤りの後は 一部だけ書けている事がある。
  - mock は 同じ誤りの組で Size・ID・Mode を保ち、WithClock の FS では ModTime が その今になる。RunTool の FS は fs_roots の外を止める。
- 利用する側がやる事: outside.FS を自前で実装している型は OverwriteAt を足す (outside.FS を埋め込んだ型と outside の mock は 不要)。

## go/v0.31.0 (2026-12-23)

- go: FS に `TryLock(path string) (unlock func(), ok bool, err error)` を足した。file の排他の印 (flock) を 待たずに試す。ccark #10018 の頼み。
  - 取れた = ok が true / 他が握っている = ok が false で err が nil / 測れない = err が在る。process を跨いで排他し 同じ process の 2 度目とも排他する (印は file の実体に付く = symlink・hard link 越しも同じ)。
  - file が無ければ FS の権限で空の file を作る (親の dir も)。在る file は 読むだけで開き 中身・権限・時刻を変えない (0444 の file・他の user の 0644 の file にも掛かる)。dir・普通の file でない物は 誤り。
  - unlock は 1 回だけ効き file を消さない。unlock を捨てても 印は process の終わりまで残る。process が終われば OS が外す。Proc の起こす子は 印を継がない。
  - 印の付いた file を 消す・Rename で置き換えると 排他が壊れる。lock の file は 消さず 中身を書く時は WriteFile を使う。
  - 待つ口と 共有の印 (LOCK_SH) は無い。flock を持たない OS (darwin・linux・BSD の外) では 誤り。
  - mock: 他の保持者は 同じ木の View (`DefaultView()` 等) の TryLock で作り その unlock で外す。`SetLockErr(path, err)` で 測れない を起こす (nil で戻す)。TryLock と 効いた Unlock を記録する。
- go: SysInfo に `PidAlive(pid int) (alive bool, err error)` を足した。番号 pid の process が居るか。ccark #10018 の頼み。
  - 居る = true (他の user の process・親が待ち終えていない zombie も) / 居ない = false で err が nil / 測れない = err が在る。0 以下と 32 bit を越える番号・unix でない OS は 測れない。
  - 番号は 使い回される = 居る は 前に記録した process と同じとは限らない。持ち主が生きている間だけ握る印には TryLock を使う。
  - mock: `SysInfoValues.AlivePids` (居る番号の組)・`UnknownPids` (測れない番号)、`SetPidAlive(pid, alive)` で途中から変える。AlivePids が nil なら 渡していない = 誤り (誰も居ない は 空の slice)。自分の Pid は いつも居る。
- 利用する側がやる事: outside.FS・outside.SysInfo を自前で実装している型は TryLock・PidAlive を足す (埋め込んだ型と outside の mock は 不要)。

## docs/v0.17.0 (2026-12-23)

- docs: file の排他 (`syscall.Flock`) の受け先を go の `FS.TryLock` に、他の process の生死 (`syscall.Kill(pid, 0)`) の受け先を go の `SysInfo.PidAlive` に決めた (app-rules.md §2・non-deterministic.md §1)。FS の監視のイベントは 今までどおり adapters/fs-watcher。
- 利用する側がやる事: `./scripts/sync-outside.sh docs docs/v0.17.0` で写しを替える。口は go/v0.31.0 から在る。

## go/v0.32.0 (2026-12-23)

- go: FileInfo に `BirthTime time.Time` を足した。file・dir の作成時刻 (dir の古さを測る口。ModTime は dir では 零の時刻)。ccark #10534 の頼み。
  - 中への書き込み・中の出入り・Rename で動かない。Stat は 辿った先、Lstat は symlink 自身の作成時刻。消して作り直せば 新しい時刻。
  - 零の時刻 (`IsZero`) = 測れない: darwin の外の OS (linux を含む) と 作成時刻を持たない file system (/dev の devfs 等)。ModTime では埋めない。
  - darwin は 更新時刻を 作成時刻より前へ直されると (touch -t・tar の展開・os.Chtimes) 作成時刻も そこまで下げ 戻さない = 実の作成より古く出る事がある。
  - mock: 置くまで 零の時刻 (WithClock でも埋めない)。`SetBirthTime(path, t)` で file と dir に (symlink は辿る)、`SetLinkBirthTime(path, t)` で symlink 自身に置く。値は 書き込み・SetModTime・clock で動かず Rename に付いて動き 作り直した path では 零に戻る。
- 利用する側がやる事: 今の code は 直さなくてよい。FileInfo を 丸ごと比べる test (real と mock の突き合わせ等) は BirthTime が違いうる。FileInfo を field 名なしで組む code が在れば 直す。

## go/v0.33.0 (2026-12-24)

- go: Proc に `Signal(pid int, sig os.Signal) error` と `SignalGroup(pgid int, sig os.Signal) error` を足した。番号で名指した process 1 つ・process group の全員へ signal を送る。ccark #10533・#10518 の頼み。
  - 居ない = os.ErrProcessDone / 送る権限が無い = fs.ErrPermission / 番号 (1 以下・32 bit を越える) か signal (nil・0 等) の誤り = fs.ErrInvalid で 送らない。errors.Is で分ける。pgid は 正の番号で渡す。
  - nil は 送れた だけを言う (止まったかは SysInfo.PidAlive で見る)。番号は 使い回される = 送る直前に 同じ process かを 呼び手が確かめる。
  - darwin は 終わったが待たれていない process だけの group に 権限が無い を返す。RunTool の Proc は 送らず ErrUndeclaredProgram。unix でない OS では 誤り。
  - mock: `WithSignal(fn)`・`WithGroupSignal(fn)` で結果を決め、`Signals()` で 届いた番号と signal を読む (Group = group 宛)。宣言しなければ 誤り。
- go: FS に `CreateExclusive(path string, data []byte) (created bool, err error)` を足した。path に何も無い時だけ file を作る (O_EXCL)。ccark #10518 の頼み。
  - 既に在る (file・dir・symlink) = false で err が nil。触らない。同時に呼んだ process のうち true は 1 つだけ。親の dir は 無ければ作る。
  - 作る事と書く事は 1 つの操作でない = 他の process は 書きかけを読みうる。true と誤りが一緒なら 作ったが書き切れていない (file は残る)。
- go: SysInfo に `Uid() int` (os.Getuid。0 は root、uid を持たない OS では -1)・`IsStdoutTTY() bool`・`IsStderrTTY() bool` を足した。ccark #10533・#10518 の頼み。
  - 実効 uid (os.Geteuid) の口は 無い。
  - mock: `SysInfoValues` の `Uid`・`IsStdoutTTY`・`IsStderrTTY`。Uid は 渡さなければ 0 = root ∴ root かで分かれる code の test は 必ず渡す。
- go: SysInfo.PidAlive の 番号の誤りも fs.ErrInvalid に当たる。
- 利用する側がやる事: outside.Proc・outside.FS・outside.SysInfo を自前で実装している型は 上の口を足す (埋め込んだ型と outside の mock は 不要)。Proc を包む型は 包んだ先の機体や範囲へ 送るのが正しいかを決めてから足す (手元の Proc へ そのまま渡すと 別の機体の番号で 手元の process を撃ちうる)。

## docs/v0.18.0 (2026-12-24)

- docs: signal を送る `syscall.Kill(pid, sig)` の受け先を go の `Proc.Signal`・`Proc.SignalGroup` に、`os.Getuid` の受け先を go の `SysInfo` (`Uid`) に決めた (app-rules.md §2)。
- 利用する側がやる事: `./scripts/sync-outside.sh docs docs/v0.18.0` で写しを替える。口は go/v0.33.0 から在る。

## go/v0.34.0 (2026-12-24)

- go: Proc に `SetNice(pid, nice int) error` と `SetNiceGroup(pgid, nice int) error` を足した。番号で名指した process・process group の優先度を決める。ccark #10518 の頼み。
  - nice は -20 から 19 の値そのもの (足し算ではない。大きいほど譲る)。居ない = os.ErrProcessDone / 権限が無い = fs.ErrPermission / 番号か nice の誤り = fs.ErrInvalid。
  - 値を小さくするのは root でなければ 権限が無い。後から起こす子は 値を継ぎ 既に居る子は変わらない。linux の値は thread ごと。RunTool の Proc は 変えず ErrUndeclaredProgram。
  - mock: `WithNice(fn)`・`WithGroupNice(fn)` で結果を決め `Nices()` で 効いた物を読む。宣言しなければ 誤り。
- go: Cmd に `InheritStdin bool` を足した (Run だけが使う)。子は 親の標準入力を そのまま使う (端末なら 子から見ても端末)。ccark #10518 の頼み。
  - Stdin・StdinReader と一緒は 誤り。Exec・Start に渡すのは 誤り。
  - 親の標準入力が端末の時に KillGroup か NewSession と一緒に渡すのは 誤り (前景から外れた子は 端末を読んだ所で止まり 終わらない)。端末でなければ 一緒に使える ∴ `KillGroup: !sys.IsTTY()` の形で分ける。
  - mock: Cmds() に残る。`WithTerminalStdin()` で 親の標準入力が端末である事を宣言する。
- go: SysInfo に `EvalSymlinks(path string) (string, error)` を足した。絶対 path の 途中と末尾の symlink を全部解いた 実体の path を返す。ccark #10516 の頼み。
  - FS の根に依らず 絶対の symlink も解く。無い path・先の無い symlink = fs.ErrNotExist / 絶対 path でない = fs.ErrInvalid / 輪 = その他の誤り。大文字と小文字は 渡した儘。
  - mock: `SysInfoValues` の `Links` (link の絶対 path → target) と `MissingPaths` (無い path)。表に無い path は そのまま返す。Links を渡さなければ 誤り。
- go: Env に `Names() []string` を足した。今 在る環境変数の名前を 名前の順で返す (値は返さない)。ccark #10544 の頼み。
  - 名前を前もって知らない物を 前方一致で探す時に使う。値は Lookup で引き、子から外す時は Cmd.Unset へ渡す (子は 親の環境から Unset を外し Env を足した物を受ける)。
  - RunTool の Env は 宣言に在る名前のうち 今 在る物だけを返す。mock は 表の名前 (Set・Unset の後)。
- 利用する側がやる事: outside.Proc を自前で実装している型は SetNice・SetNiceGroup を、outside.SysInfo なら EvalSymlinks を、outside.Env なら Names を足す (埋め込んだ型と outside の mock は 不要)。

## docs/v0.19.0 (2026-12-24)

- docs: `filepath.EvalSymlinks` の受け先を go の `SysInfo` (`EvalSymlinks`) に、`syscall.Setpriority` の受け先を go の `Proc.SetNice`・`Proc.SetNiceGroup` に決めた (app-rules.md §2)。
- 利用する側がやる事: `./scripts/sync-outside.sh docs docs/v0.19.0` で写しを替える。口は go/v0.34.0 から在る。

## go/v0.35.0 (2026-12-24)

- go: FileInfo に `Owner FileOwner` (`UID`・`GID int`、`Known bool`) を足した。file・dir・symlink の持ち主の番号。Stat は 辿った先、Lstat は symlink 自身。ccark #10534 の頼み。
  - Known が false = 測れない (unix でない OS)。番号の 0 は root ∴ 番号の前に 必ず Known を見る。
  - mock: 置くまで Known = false。`SetOwner(path, owner)` で file と dir に (symlink は辿る)、`SetLinkOwner(path, owner)` で symlink 自身に置く。root の持ち物は `FileOwner{Known: true}`。書き込みで動かず Rename に付き 作り直した path では Known = false に戻る。
- go: SysInfo に `UserNameOf(uid int) (name string, ok bool, err error)` と `GroupNameOf(gid int) (name string, ok bool, err error)` を足した。user・group の番号の名前を引く。ccark #10534 の頼み。
  - 在る = ok が true / その番号は 無い = ok が false で err が nil / 引けない = err が在る。番号の誤りは fs.ErrInvalid。自分の名前は `UserNameOf(Uid())`。
  - unix でない OS では 誤り。cgo 無しの linux は /etc/passwd・/etc/group だけを見る。
  - mock: `SysInfoValues` の `UserNames`・`GroupNames` (番号 → 名前)。表に無い番号は 無い。渡さなければ 誤り。
- 利用する側がやる事: outside.SysInfo を自前で実装している型は UserNameOf・GroupNameOf を足す (埋め込んだ型と outside の mock は 不要)。FileInfo を 丸ごと比べる test は Owner が違いうる。

## docs/v0.20.0 (2026-12-24)

- docs: `os/user` の受け先を go の `SysInfo` (`UserNameOf`・`GroupNameOf`) に、`syscall.Stat_t` の持ち主・識別・作成時刻の受け先を go の `FileInfo` (`Owner`・`ID`・`BirthTime`) に決めた (app-rules.md §2)。
- 利用する側がやる事: `./scripts/sync-outside.sh docs docs/v0.20.0` で写しを替える。口は go/v0.35.0 から在る。

## go/v0.36.0 (2026-12-24)

- go: FS に `WriteFileSync(path string, data []byte) error` を足した。WriteFile と同じ動きの後 file の中身と path を引くのに通る dir (親の dir から根まで。symlink の先も) を fsync してから nil を返す。yaoyorozu#483 の頼み。
  - 途中で落ちれば 欠けうるのは WriteFile と同じ。欠けを見せない書き方 = 一時の名前へ WriteFileSync → Link → 一時の名前を Remove。
- go: FS に `Link(from, to string) error` を足した。from と同じ実体を指す hard link を to に作り to を引くのに通る dir を fsync してから nil を返す。yaoyorozu#483 の頼み。
  - to に何かが在る (先の無い symlink も) = 何も変えずに fs.ErrExist / from か to の親の dir が無い = fs.ErrNotExist / from が dir・symlink = その他の誤り。同時に呼んだうち 作れるのは 1 つだけ。
  - from の中身は fsync しない。fs.ErrExist は 相手が fsync を終えた事を言わない。fsync の失敗の後は to が出来ている事がある。
- どちらも unix でない OS では 何も書かずに errors.ErrUnsupported。dir の深さだけ fsync する ∴ 何度も呼ぶ所には向かない。
- mock: Link は 実体を共有する (中身・権限・時刻・持ち主・ID)。WriteFileSync は WriteFile と同じで 記録の名前が WriteFileSync。SetID は 識別だけを替え 中身を共有しない (今のまま)。
- mock: symlink の target の `..` は 途中の symlink を解いた後の親へ戻る (real と同じ)。
- 利用する側がやる事: outside.FS を自前で実装している型は WriteFileSync・Link を足す (埋め込んだ型と outside の mock は 不要)。

## go/v0.37.0 (2026-12-24)

- go: FS に `AppendFileSync(path string, data []byte) error` を足した。AppendFile と同じ動きの後 file の中身と path を引くのに通る dir (親の dir から根まで) を fsync してから nil を返す。ccark #10518 の頼み。
  - 在る file へ足す時も dir を毎回 fsync する。途中で落ちるか書き込みに失敗すれば 足した data は 途中で切れうる。unix でない OS では 何も書かずに errors.ErrUnsupported。
- go: `ErrNotSynced` を足した。変更は全部済んだが fsync に失敗した事を表し 元の誤りにも errors.Is で当たる。AppendFileSync・WriteFileSync・OverwriteAt・Link が返す。
  - これに当たらない誤りは 変更が済んでいない (一部だけ書けている事はある)。もう一度 fsync して nil でも 前の分が残るとは言えない。
- mock: `SetSyncErr(path, err)` で上の 4 つの口の fsync を失敗させる (中身は変わる)。nil で元に戻す。
- 利用する側がやる事: outside.FS を自前で実装している型は AppendFileSync を足す (埋め込んだ型と outside の mock は 不要)。

## go/v0.38.0 (2026-12-24)

- go: Env に `LookupUntracked(name string) (value string, ok bool)` を足した。Lookup と同じ値を返すが 読んだ事を go の test の入力に記録させない (値が変わっても test の cache は外れない)。ccark #10544 の頼み。
  - 結果が その値に依らない読み (test の入口で HOME 等を置き換えるために前の値を見る) だけに使う。依る読みに使うと 古い合格が残る。
  - 値を並べた一覧 (os.Environ の形) は 足さない (設計の Env の rule)。RunTool の Env は 宣言に在る名前だけを返す。mock は Lookup と同じで 記録の名前が LookupUntracked。
- go: NewFS・NewPrivateFS・NewReadOnlyFS・NewExecFS の 根が dir でない時の誤りが syscall.ENOTDIR に errors.Is で当たるようにした。ccark #10544 の頼み。
  - 根の確かめは root を開かない ∴ root も その親も 読めなくても 辿れれば通る (前からの動き。口の約束と test にした)。絶対 path の dir が在るかを見る口は これで足りる。
- 利用する側がやる事: outside.Env を自前で実装している型は LookupUntracked を足す (埋め込んだ型と outside の mock は 不要)。

## docs/v0.21.0 (2026-12-24)

- docs: `os.Environ` の受け先を go の `Env` (`Names`・`Lookup`・`LookupUntracked`) に決めた (app-rules.md §2)。
- 利用する側がやる事: `./scripts/sync-outside.sh docs docs/v0.21.0` で写しを替える。口は go/v0.38.0 から在る。

## go/v0.39.0 (2026-12-24)

- go: FS に `TryRLock(path string) (unlock func(), ok bool, err error)` を足した。在る file の共有の印 (flock の LOCK_SH) を 待たずに試す。ccark #9967 の頼み。
  - 読み手どうしは同時に取れ TryLock (と flock の LOCK_EX) とは取り合う。他が排他を握っている = ok が false で err が nil / 測れない = err が在る。
  - file も親の dir も作らない (無い path は fs.ErrNotExist)。読めない file は fs.ErrPermission。共有から排他への付け替えは無い。
  - mock: TryLock と同じ印を取り合う。SetLockErr は TryRLock にも効く。
- 利用する側がやる事: outside.FS を自前で実装している型は TryRLock を足す (埋め込んだ型と outside の mock は 不要)。

## docs/v0.22.0 (2026-12-24)

- docs: `syscall.Flock` の共有の印の受け先を go の `FS.TryRLock` に決めた (app-rules.md §2・non-deterministic.md)。
- 利用する側がやる事: `./scripts/sync-outside.sh docs docs/v0.22.0` で写しを替える。口は go/v0.39.0 から在る。

## docs/v0.23.0 (2026-12-24)

- docs: 付け替えの最終の確かめ (operations.md §6 の 5) で `ccark prepush-gate --full` を付けるのは 取り込んだ版で全部を 1 度も回していない時の 1 回だけと決めた。2 回目からは付けず 変えた所と 使い回しの記録で済ませる。demaetei の頼み。
- 利用する側がやる事: `./scripts/sync-outside.sh docs docs/v0.23.0` で写しを替える。急がない。

## go/v0.40.0 (2026-12-24)

- go: FS に `RenameSync(from, to string) error` を足した。Rename と同じ動きの後 to を引くのに通る dir (親の dir から根まで) と from の親の dir を fsync してから nil を返す。ccark #10633 の頼み。
  - 欠けを見せずに file を置き換える書き方 = 同じ dir の一時の名前へ WriteFileSync してから RenameSync。from の中身は fsync しない。
  - 移せたが fsync に失敗した = ErrNotSynced (戻さない)。他の誤りは 移せていない。unix でない OS では 何も移さずに errors.ErrUnsupported。
- go: OverwriteAt の説明に、fsync するのは file の中身だけで 直前の Rename が残る事は言わない と書いた (動きは変わらない)。
- mock: SetSyncErr は to を引数にした RenameSync にも効く。
- 利用する側がやる事: outside.FS を自前で実装している型は RenameSync を足す (埋め込んだ型と outside の mock は 不要)。

## go/v0.41.0 (2026-12-25)

- go: signal で死んだ子の `Proc.Run` の返し方を 口の約束と test にした (TC-OUT-PROC-SIGNALED。real の動きは変わらない)。ccark #10655 の頼み。
  - 外から届いた signal (HUP・TERM・KILL 等) で死んだ子 = 誤りが在り ExitCode 0・Killed = false。ctx の終わりで止めた子 = 誤りが在り ExitCode 0・Killed = true。どちらの 0 も 合格の 0 ではない = 誤りを先に見る。
  - signal を受けた子が 自分で code を返した時 (shell 等が 中の program の死を 128+番号 で返す時も) は その code で 誤り無し。
- mock: ctx の終わりで止めた時 関数が返した ExitCode を 0 にする (real に合わせた)。
- 利用する側がやる事: 無い。ctx で止めた mock の子の ExitCode を見ている test が在れば 0 に直す。

## go/v0.42.0 (2026-12-25)

- go: `Proc.Run` が 子の code を持たずに誤りを返す時 (起こせない・signal で死んだ・ctx の終わりで止めた) の `Result.ExitCode` を -1 にした (前は 0)。意味を変える変更。ccark #10655 の頼み。
  - 誤りを見忘れた呼び手に 合格の 0 と読ませないため。os/exec の ExitCode() と同じ値。
  - 誤りが在っても 子が自分で終えていれば (StdinReader・writer の誤り等) その code = 0 もありうる。誤りを先に見る事は 変わらない。
- mock: 同じ形にした。関数が 誤りと ExitCode 0 を一緒に返したら -1 になる (0 以外は そのまま)。
- 利用する側がやる事: 誤りが在る時に `ExitCode == 0` を 起きなかった と読む code と、誤りの時の ExitCode を 0 と比べる test が在れば -1 に直す。outside.Proc を自前で実装している型も 同じ値を返す。

## go/v0.43.0 (2026-12-25)

- go: 口 `ProcTable` を足した (`Set`・`Base` の field、`NewProcTable()`)。この機体で動いている process を読む。何も送らない。ccark の seat (10518-mobile-hold-decl) の頼み。
  - `List() ([]ProcInfo, error)`: 番号・親・group・session・実効 uid・始まった時刻 (μs)・CPU 時間・終わったが待たれていないか・実行 file の名。1 件の一部だけ読めない時は `Reading` の欄の `Get()` が 訳を返す。
  - `Cwds(ids []ProcID) ([]Reading[string], error)`: 今の作業 dir を まとめて読む。
  - `EnvOf(id ProcID, names ...string) (map[string]string, error)`: 起きた時の環境変数のうち 名指した名だけ。OS が見せない process は `ErrEnvHidden`。
  - `ProcID` = 番号と 始まった時刻の組。Cwds・EnvOf は 読む前と後で 同じ process かを確かめ、違えば os.ErrProcessDone。
  - real は darwin だけ。他の OS は errors.ErrUnsupported。
- mock: `outsidemock.ProcTable` (`NewProcTable(entries...)`・`SetProcs`・`OnRead`・`SetListErr`)。
- 利用する側がやる事: 無い (前からの口は 変わらない)。

## docs/v0.24.0 (2026-12-25)

- docs: 他の process の様子を読む物 (`ps`・`lsof`・sysctl) の受け先を go の `ProcTable` に決めた (app-rules.md §2)。
- 利用する側がやる事: `./scripts/sync-outside.sh docs docs/v0.24.0` で写しを替える。口は go/v0.43.0 から在る。

## go/v0.44.0 (2026-12-25)

- go: FileInfo に `EntriesTime time.Time` を足した。dir の直下の entry が最後に出入りした時刻 (OS の dir の更新時刻)。ccark #10645 の頼み。
  - 作る・消す・名を替える・移すで動く。中の file の中身の書き換え・孫の出入り・dir 自身の Rename では動かない。Stat は 辿った先の dir、Lstat は dir 自身。file と symlink は 零の時刻。ModTime の意味は変わらない。
  - dir の零の時刻 (`IsZero`) = 測れない (OS が 1970 年以前を返す)。動いていない と読まない。
  - 値は file system の刻みに切り捨てられ 実際の出入りより前に出る (APFS は ns、HFS+ は 1 秒、FAT は 2 秒)。touch 等で過去へ直されると 出入りの跡は残らない。
- mock: 直下の出入りで WithClock の clock の今になる (clock が無ければ 零の時刻)。`SetEntriesTime(path, t)` で dir に置く。NewFS の木の dir は 置くか 出入りが在るまで 零の時刻。
- mock: 直した。途中が file の `MkdirAll`・`WriteFile` 等が 誤りを返したのに その先の dir を木に残していた。何も残さない (real と同じ)。
- 利用する側がやる事: 無い。FileInfo を 丸ごと比べる test は dir の EntriesTime が違いうる。FileInfo を field 名なしで組み立てている所は 1 つ足す。
