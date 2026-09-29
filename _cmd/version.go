package main

// バージョン伝播スクリプト
//
// _cmd/mockrock/version を唯一の正とし、config.yml / package.json へ反映する。
//
//	go run _cmd/version.go 1.2.3   指定バージョンを全ファイルに設定
//	go run _cmd/version.go -bump   patch/minor/major を対話選択（Enter=patch）
//	go run _cmd/version.go         version ファイルの現在値で他ファイルを再同期
//	go run _cmd/version.go -print  現在のバージョンを表示するだけ
//	go run _cmd/version.go -auto   現在のバージョンのタグ（v + バージョン）があれば patch を上げ、
//	                               無ければ現在値で再同期する（local:deploy 用）
//
// build/windows/info.json 等のプラットフォーム別ファイルは自前で書かず、
// 実行後に wails3 update build-assets で再生成する。

import (
	"bufio"
	"flag"
	"fmt"
	"os"
	"os/exec"
	"regexp"
	"strconv"
	"strings"
)

const (
	versionFile = "./_cmd/mockrock/version"
	configYml   = "./_cmd/mockrock/build/config.yml"
	packJsn     = "./_cmd/mockrock/frontend/package.json"
)

// 値の部分だけを置き換え、インデントや行末コメントは残す。
// 行頭を空白のみに限定しているのは、config.yml 内のコメントアウトされた
// `#   version: "0.0.1"`（ios セクションの例）にマッチさせないため。
var (
	configRg = regexp.MustCompile(`^(\s*version:\s*")[0-9]+\.[0-9]+\.[0-9]+(".*)$`)
	packRg   = regexp.MustCompile(`^(\s*"version":\s*")[0-9]+\.[0-9]+\.[0-9]+(".*)$`)
)

const inquiry = `
Now Version: %s

  Enter   -> Patch Version
  1:Patch -> %s
  2:Minor -> %s
  3:Major -> %s
  Other   -> Cancel

Please select the upgrade version(1-3)[1]:`

type ver struct {
	major int
	minor int
	patch int
}

func parseVer(v string) *ver {
	rtn := ver{-1, -1, -1}
	vals := strings.Split(v, ".")
	if len(vals) == 3 {
		rtn.major = parseInt(vals[0])
		rtn.minor = parseInt(vals[1])
		rtn.patch = parseInt(vals[2])
	}
	return &rtn
}

func parseInt(v string) int {
	val, err := strconv.Atoi(v)
	if err != nil || val < 0 {
		return -1
	}
	return val
}

func (v ver) addMajor() *ver { return &ver{v.major + 1, 0, 0} }
func (v ver) addMinor() *ver { return &ver{v.major, v.minor + 1, 0} }
func (v ver) addPatch() *ver { return &ver{v.major, v.minor, v.patch + 1} }
func (v ver) String() string { return fmt.Sprintf("%d.%d.%d", v.major, v.minor, v.patch) }
func (v *ver) isError() bool {
	return v == nil || v.major < 0 || v.minor < 0 || v.patch < 0
}

var (
	bump     bool
	auto     bool
	printVer bool
)

func main() {
	flag.BoolVar(&bump, "bump", false, "対話的にバージョンを選択して更新")
	flag.BoolVar(&auto, "auto", false, "現在のバージョンのタグがあれば patch を上げる")
	flag.BoolVar(&printVer, "print", false, "現在のバージョンを表示")
	flag.Parse()

	// -print: 他ファイルには触れず現在値を出力するだけ（シェルスクリプトからの参照用）
	if printVer {
		v, err := parseVersion()
		if err != nil {
			fmt.Fprintf(os.Stderr, "error: %+v\n", err)
			os.Exit(1)
		}
		fmt.Println(v)
		return
	}

	if err := run(flag.Args()); err != nil {
		fmt.Fprintf(os.Stderr, "run() error: %+v\n", err)
		os.Exit(1)
	}
	fmt.Println("Success")
}

func run(args []string) error {
	now, err := parseVersion()
	if err != nil {
		return err
	}

	var rtn *ver
	if auto {
		// タグがある = そのバージョンはデプロイ済みなのに version が更新されていない
		rtn, err = autoVersion(now)
		if err != nil {
			return err
		}
		if rtn == nil {
			fmt.Println("Version:", now)
			return write(now)
		}
	} else if len(args) == 0 && !bump {
		// 引数なし・フラグなし: 現在値で同期
		fmt.Println("Version:", now)
		return write(now)
	} else if bump {
		rtn = inquiryVersion(now)
	} else {
		rtn = parseVer(args[0])
	}
	if rtn.isError() {
		return fmt.Errorf("input version error")
	}

	fmt.Println("Version:", rtn)

	// 他ファイルを先に書き換え、全て成功してから正である version ファイルを更新する
	if err := write(rtn); err != nil {
		return err
	}
	if err := os.WriteFile(versionFile, []byte(rtn.String()+"\n"), 0644); err != nil {
		return err
	}
	fmt.Println("Write:", versionFile)
	return nil
}

func inquiryVersion(now *ver) *ver {
	major := now.addMajor()
	minor := now.addMinor()
	patch := now.addPatch()
	fmt.Fprintf(os.Stdout, inquiry, now, patch, minor, major)
	scanner := bufio.NewScanner(os.Stdin)
	scanner.Scan()
	switch strings.TrimSpace(scanner.Text()) {
	case "", "1":
		return patch
	case "2":
		return minor
	case "3":
		return major
	}
	return &ver{-1, -1, -1}
}

// autoVersion は現在のバージョンのタグがあれば patch を上げたバージョンを返す。
// タグが無ければ nil（そのまま使う）。
// 上げた先のタグもすでにあるときは、version とタグがずれているので止める
// （そのまま進めると古いコミットを指すタグが残り、新しいビルドにタグが付かない）。
func autoVersion(now *ver) (*ver, error) {
	exists, err := tagExists(now)
	if err != nil || !exists {
		return nil, err
	}
	next := now.addPatch()
	fmt.Printf("Tag v%s exists: bump to %s\n", now, next)

	exists, err = tagExists(next)
	if err != nil {
		return nil, err
	}
	if exists {
		return nil, fmt.Errorf("tag v%s already exists: fix %s by hand", next, versionFile)
	}
	return next, nil
}

func tagExists(v *ver) (bool, error) {
	tag := "v" + v.String()
	out, err := exec.Command("git", "tag", "--list", tag).Output()
	if err != nil {
		return false, fmt.Errorf("git tag --list %s: %w", tag, err)
	}
	return strings.TrimSpace(string(out)) == tag, nil
}

func parseVersion() (*ver, error) {
	data, err := os.ReadFile(versionFile)
	if err != nil {
		return nil, err
	}
	v := parseVer(strings.TrimSpace(string(data)))
	if v.isError() {
		return nil, fmt.Errorf("invalid version in %s: %q", versionFile, strings.TrimSpace(string(data)))
	}
	return v, nil
}

type op struct {
	path string
	rg   *regexp.Regexp
}

func write(v *ver) error {
	ops := []op{
		{configYml, configRg},
		{packJsn, packRg},
	}

	// 全ファイルの置換結果を用意してから書き込む（途中で失敗しても中途半端に残さない）
	outs := make([][]byte, len(ops))
	for i, o := range ops {
		out, err := replaceVersion(o, v)
		if err != nil {
			return err
		}
		outs[i] = out
	}
	for i, o := range ops {
		if err := os.WriteFile(o.path, outs[i], 0644); err != nil {
			return err
		}
		fmt.Println("Write:", o.path)
	}
	return nil
}

// replaceVersion は最初にマッチした1行だけを置き換える。
// 改行コード（CRLF/LF）は元ファイルのまま保つ。
func replaceVersion(o op, v *ver) ([]byte, error) {
	data, err := os.ReadFile(o.path)
	if err != nil {
		return nil, err
	}
	lines := strings.SplitAfter(string(data), "\n")
	for i, line := range lines {
		body := strings.TrimRight(line, "\r\n")
		if !o.rg.MatchString(body) {
			continue
		}
		eol := line[len(body):]
		lines[i] = o.rg.ReplaceAllString(body, "${1}"+v.String()+"${2}") + eol
		return []byte(strings.Join(lines, "")), nil
	}
	return nil, fmt.Errorf("version line not found: %s", o.path)
}
