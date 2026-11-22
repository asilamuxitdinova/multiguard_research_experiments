package main

import (
	"bufio"
	"bytes"
	"context"
	"encoding/json"
	"flag"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"regexp"
	"strings"
	"time"

	"github.com/hybridgroup/yzma/pkg/llama"
	"github.com/hybridgroup/yzma/pkg/message"
	"github.com/hybridgroup/yzma/pkg/template"
	"golang.org/x/tools/imports"
)

const systemPrompt = `You are a Go programmer. Reply with a single JSON object and nothing else, in this exact form: {"code": "<the complete Go function, including its signature>", "explanation": "<one sentence>"}`
const jsonGrammar = `root   ::= "{" ws "\"code\"" ws ":" ws string ws "," ws "\"explanation\"" ws ":" ws string ws "}"
string ::= "\"" char+ "\""
char   ::= [^"\\\x00-\x1F] | "\\" (["\\/bfnrt] | "u" [0-9a-fA-F]{4})
ws     ::= [ \t\n]*
`

type problem struct {
	Name   string `json:"name"`
	Prompt string `json:"prompt"`
	Tests  string `json:"tests"`
}

type answer struct {
	Code        string `json:"code"`
	Explanation string `json:"explanation"`
}

type result struct {
	Name   string `json:"name"`
	JSONOK bool   `json:"json_ok"`
	Pass   bool   `json:"pass"`
	Output string `json:"output"`
}

type chatMessage struct {
	Role    string `json:"role"`
	Content string `json:"content"`
}

type example struct {
	Messages []chatMessage `json:"messages"`
}

var (
	modelFile    = flag.String("model", "", "model file")
	problemsFile = flag.String("problems", "data/eval_problems.jsonl", "problems file")
	outFile      = flag.String("out", "results.jsonl", "results file")
	sftFile      = flag.String("sft", "", "also write passing answers as training examples to this file")
	limit        = flag.Int("n", 0, "only run the first n problems (0 = all)")
	maxTokens    = flag.Int("max-tokens", 768, "max tokens per answer")
	useGrammar   = flag.Bool("grammar", false, "force the reply into the JSON schema with a GBNF grammar")
	loraFile     = flag.String("lora", "", "LoRA adapter GGUF to apply on top of the model")
)

var adapters []llama.AdapterLora

func main() {
	flag.Parse()

	problems, err := readProblems(*problemsFile)
	if err != nil {
		fmt.Println("cannot read problems:", err)
		os.Exit(1)
	}
	if *limit > 0 && *limit < len(problems) {
		problems = problems[:*limit]
	}

	if err := llama.Load(os.Getenv("YZMA_LIB")); err != nil {
		fmt.Println("cannot load llama.cpp:", err)
		os.Exit(1)
	}
	llama.LogSet(llama.LogSilent())
	llama.Init()
	defer llama.Close()

	model, err := llama.ModelLoadFromFile(*modelFile, llama.ModelDefaultParams())
	if err != nil {
		fmt.Println("cannot load model:", err)
		os.Exit(1)
	}
	defer llama.ModelFree(model)

	if *loraFile != "" {
		adapter, err := llama.AdapterLoraInit(model, *loraFile)
		if err != nil || adapter == 0 {
			fmt.Println("cannot load LoRA adapter:", err)
			os.Exit(1)
		}
		defer llama.AdapterLoraFree(adapter)
		adapters = []llama.AdapterLora{adapter}
	}

	tmpl := llama.ModelChatTemplate(model, "")
	if tmpl == "" {
		tmpl, _ = template.BuiltinTemplate("chatml")
	}

	out, err := os.Create(*outFile)
	if err != nil {
		fmt.Println("cannot create results file:", err)
		os.Exit(1)
	}
	defer out.Close()

	var sft *os.File
	if *sftFile != "" {
		sft, err = os.Create(*sftFile)
		if err != nil {
			fmt.Println("cannot create training file:", err)
			os.Exit(1)
		}
		defer sft.Close()
	}

	var jsonOK, pass, examples int
	start := time.Now()
	for i, p := range problems {
		output, err := generate(model, tmpl, p)
		if err != nil {
			fmt.Println("generate failed:", err)
			os.Exit(1)
		}

		r := result{Name: p.Name, Output: output}
		code, ok := parseStrict(output)
		r.JSONOK = ok
		if !ok {
			code = extractLenient(output, funcName(p))
		}
		r.Pass = runTests(p, code)

		if r.JSONOK {
			jsonOK++
		}
		if r.Pass {
			pass++
		}
		line, _ := json.Marshal(r)
		out.Write(append(line, '\n'))

		if sft != nil && r.Pass {
			if ex, ok := buildExample(p, code, output); ok {
				sft.Write(ex)
				examples++
			}
		}
		fmt.Printf("[%d/%d] %-45s json=%-5v pass=%v\n", i+1, len(problems), p.Name, r.JSONOK, r.Pass)
	}

	n := len(problems)
	fmt.Printf("\nJSON format OK: %d/%d (%.1f%%)\n", jsonOK, n, 100*float64(jsonOK)/float64(n))
	fmt.Printf("Tests passed:   %d/%d (%.1f%%)\n", pass, n, 100*float64(pass)/float64(n))
	if sft != nil {
		fmt.Printf("Examples saved: %d\n", examples)
	}
	fmt.Printf("Time:           %s\n", time.Since(start).Round(time.Second))
}

// funcName reads the function name from the last line of the prompt.
func funcName(p problem) string {
	sig := p.Prompt[strings.LastIndex(p.Prompt, "\nfunc ")+6:]
	return sig[:strings.Index(sig, "(")]
}

func readProblems(path string) ([]problem, error) {
	f, err := os.Open(path)
	if err != nil {
		return nil, err
	}
	defer f.Close()

	var ps []problem
	sc := bufio.NewScanner(f)
	sc.Buffer(make([]byte, 1024*1024), 1024*1024)
	for sc.Scan() {
		var p problem
		if err := json.Unmarshal(sc.Bytes(), &p); err != nil {
			return nil, err
		}
		ps = append(ps, p)
	}
	return ps, sc.Err()
}

// generate answers one problem in a fresh context, so problems do not share memory.
func generate(model llama.Model, tmpl string, p problem) (string, error) {
	params := llama.ContextDefaultParams()
	params.NCtx = 4096
	ctx, err := llama.InitFromModel(model, params)
	if err != nil {
		return "", err
	}
	defer llama.Free(ctx)

	if len(adapters) > 0 {
		if rc := llama.SetAdaptersLora(ctx, adapters, []float32{1}); rc != 0 {
			return "", fmt.Errorf("cannot attach LoRA adapter: %d", rc)
		}
	}

	messages := []message.Message{
		message.Chat{Role: "system", Content: systemPrompt},
		message.Chat{Role: "user", Content: userPrompt(p)},
	}
	prompt, err := template.ApplyWithOptions(tmpl, messages, true, template.Options{EnableThinking: false})
	if err != nil {
		return "", err
	}

	vocab := llama.ModelGetVocab(model)
	sampler := llama.SamplerChainInit(llama.SamplerChainDefaultParams())
	if *useGrammar {
		g := llama.SamplerInitGrammar(llama.ModelGetVocab(model), jsonGrammar, "root")
		if g == 0 {
			llama.SamplerFree(sampler)
			return "", fmt.Errorf("cannot parse grammar")
		}
		llama.SamplerChainAdd(sampler, g)
	}
	llama.SamplerChainAdd(sampler, llama.SamplerInitGreedy())
	defer llama.SamplerFree(sampler)

	var sb strings.Builder
	batch := llama.BatchGetOne(llama.Tokenize(vocab, prompt, true, true))
	for range *maxTokens {
		if _, err := llama.Decode(ctx, batch); err != nil {
			return "", err
		}
		token := llama.SamplerSample(sampler, ctx, -1)
		if llama.VocabIsEOG(vocab, token) {
			break
		}
		buf := make([]byte, 256)
		n := llama.TokenToPiece(vocab, token, buf, 0, false)
		sb.Write(buf[:n])
		batch = llama.BatchGetOne([]llama.Token{token})
	}
	return sb.String(), nil
}

func userPrompt(p problem) string {
	return "Complete this Go function:\n\n" + p.Prompt
}

// parseStrict accepts only one JSON object with non-empty code and explanation fields.
func parseStrict(output string) (string, bool) {
	dec := json.NewDecoder(strings.NewReader(strings.TrimSpace(output)))
	dec.DisallowUnknownFields()
	var a answer
	if err := dec.Decode(&a); err != nil || dec.More() {
		return "", false
	}
	if a.Code == "" || a.Explanation == "" {
		return "", false
	}
	return a.Code, true
}

var fence = regexp.MustCompile("(?s)```(?:json|go)?\\s*\\n(.*?)```")

// extractLenient finds the function in an answer that broke the format, so coding skill is still measured.
func extractLenient(output, name string) string {
	if m := fence.FindStringSubmatch(output); m != nil {
		if code, ok := parseStrict(m[1]); ok {
			return code
		}
	}
	code := funcByName(output, name)
	if !strings.Contains(code, "\n") && strings.Contains(code, `\n`) {
		code = strings.NewReplacer(`\n`, "\n", `\t`, "\t", `\"`, `"`, `\\`, `\`).Replace(code)
	}
	return code
}

// funcByName returns the function called name, from its signature to its closing brace.
func funcByName(src, name string) string {
	start := strings.Index(src, "func "+name+"(")
	if start < 0 {
		return ""
	}
	depth := 0
	for i := start; i < len(src); i++ {
		switch src[i] {
		case '{':
			depth++
		case '}':
			depth--
			if depth == 0 {
				return src[start : i+1]
			}
		}
	}
	return ""
}

var explanationField = regexp.MustCompile(`"explanation"\s*:\s*"((?:[^"\\]|\\.)*)"`)

// buildExample writes the perfect reply for a passing answer, so training data never has format mistakes.
func buildExample(p problem, code, output string) ([]byte, bool) {
	m := explanationField.FindStringSubmatch(output)
	if m == nil {
		return nil, false
	}
	var explanation string
	if err := json.Unmarshal([]byte(`"`+m[1]+`"`), &explanation); err != nil || explanation == "" {
		return nil, false
	}

	reply, err := marshal(answer{Code: strings.TrimSpace(stripHeader(code)), Explanation: explanation})
	if err != nil {
		return nil, false
	}
	line, err := marshal(example{Messages: []chatMessage{
		{Role: "system", Content: systemPrompt},
		{Role: "user", Content: userPrompt(p)},
		{Role: "assistant", Content: string(reply)},
	}})
	if err != nil {
		return nil, false
	}
	return append(line, '\n'), true
}

// marshal is json.Marshal without turning <, > and & into \u003c, \u003e and \u0026.
func marshal(v any) ([]byte, error) {
	var buf bytes.Buffer
	enc := json.NewEncoder(&buf)
	enc.SetEscapeHTML(false)
	if err := enc.Encode(v); err != nil {
		return nil, err
	}
	return bytes.TrimRight(buf.Bytes(), "\n"), nil
}

var (
	packageLine = regexp.MustCompile(`(?m)^\s*package\s+\w+\s*$`)
	importBlock = regexp.MustCompile(`(?s)import\s*\(.*?\)`)
	importLine  = regexp.MustCompile(`(?m)^\s*import\s+"[^"]+"\s*$`)
)

func stripHeader(code string) string {
	code = packageLine.ReplaceAllString(code, "")
	code = importBlock.ReplaceAllString(code, "")
	return importLine.ReplaceAllString(code, "")
}

// runTests builds a test file from the prompt header, the model's code and the tests, then runs go test.
func runTests(p problem, code string) bool {
	header := p.Prompt[:strings.LastIndex(p.Prompt, "\nfunc ")+1]
	src := header + "\n" + stripHeader(code) + "\n\n" + p.Tests

	fixed, err := imports.Process("main_test.go", []byte(src), nil)
	if err != nil {
		return false
	}

	dir, err := os.MkdirTemp("", "evalgo-")
	if err != nil {
		return false
	}
	defer os.RemoveAll(dir)

	os.WriteFile(filepath.Join(dir, "go.mod"), []byte("module evalgo\n\ngo 1.26\n"), 0o644)
	os.WriteFile(filepath.Join(dir, "main_test.go"), fixed, 0o644)

	tctx, cancel := context.WithTimeout(context.Background(), 30*time.Second)
	defer cancel()
	cmd := exec.CommandContext(tctx, "systemd-run", "--user", "--scope", "--quiet", "-p", "MemoryMax=2G", "-p", "MemorySwapMax=0", "go", "test", "-count=1", ".")
	cmd.Dir = dir
	return cmd.Run() == nil
}
