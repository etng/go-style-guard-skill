package main

import (
	"bufio"
	"bytes"
	"flag"
	"fmt"
	"io/fs"
	"os"
	"path/filepath"
	"regexp"
	"sort"
	"strings"
	"time"
	"unicode"

	"gopkg.in/yaml.v3"
)

type Config struct {
	Scope     ScopeConfig     `json:"scope" yaml:"scope"`
	Naming    NamingConfig    `json:"naming" yaml:"naming"`
	Scheduler SchedulerConfig `json:"scheduler" yaml:"scheduler"`
}

type OverlayConfig struct {
	Scope     *ScopeOverlayConfig     `yaml:"scope"`
	Naming    *NamingOverlayConfig    `yaml:"naming"`
	Scheduler *SchedulerOverlayConfig `yaml:"scheduler"`
}

type ScopeConfig struct {
	IncludePaths        []string `json:"include_paths" yaml:"include_paths"`
	ExcludePathContains []string `json:"exclude_path_contains" yaml:"exclude_path_contains"`
	ExcludeFileSuffixes []string `json:"exclude_file_suffixes" yaml:"exclude_file_suffixes"`
}

type ScopeOverlayConfig struct {
	IncludePaths        []string `yaml:"include_paths"`
	ExcludePathContains []string `yaml:"exclude_path_contains"`
	ExcludeFileSuffixes []string `yaml:"exclude_file_suffixes"`
}

type NamingConfig struct {
	Receiver             ReceiverNamingConfig `json:"receiver" yaml:"receiver"`
	GenericNameBlacklist []string             `json:"generic_name_blacklist" yaml:"generic_name_blacklist"`
	Symbol               SymbolNamingConfig   `json:"symbol" yaml:"symbol"`
	Local                LocalNamingConfig    `json:"local" yaml:"local"`
}

type NamingOverlayConfig struct {
	Receiver             *ReceiverNamingOverlayConfig `yaml:"receiver"`
	GenericNameBlacklist []string                     `yaml:"generic_name_blacklist"`
	Symbol               *SymbolNamingOverlayConfig   `yaml:"symbol"`
	Local                *LocalNamingOverlayConfig    `yaml:"local"`
}

type ReceiverNamingConfig struct {
	MaxLen          int      `json:"max_len" yaml:"max_len"`
	Whitelist       []string `json:"whitelist" yaml:"whitelist"`
	BlacklistTokens []string `json:"blacklist_tokens" yaml:"blacklist_tokens"`
}

type ReceiverNamingOverlayConfig struct {
	MaxLen          *int     `yaml:"max_len"`
	Whitelist       []string `yaml:"whitelist"`
	BlacklistTokens []string `yaml:"blacklist_tokens"`
}

type SymbolNamingConfig struct {
	BlacklistTokens     []string `json:"blacklist_tokens" yaml:"blacklist_tokens"`
	ShortTokenWhitelist []string `json:"short_token_whitelist" yaml:"short_token_whitelist"`
}

type SymbolNamingOverlayConfig struct {
	BlacklistTokens     []string `yaml:"blacklist_tokens"`
	ShortTokenWhitelist []string `yaml:"short_token_whitelist"`
}

type LocalNamingConfig struct {
	ShortNameWhitelist []string `json:"short_name_whitelist" yaml:"short_name_whitelist"`
}

type LocalNamingOverlayConfig struct {
	ShortNameWhitelist []string `yaml:"short_name_whitelist"`
}

type SchedulerConfig struct {
	AllowPathContains []string `json:"allow_path_contains" yaml:"allow_path_contains"`
}

type SchedulerOverlayConfig struct {
	AllowPathContains []string `yaml:"allow_path_contains"`
}

type Issue struct {
	Severity string
	Rule     string
	File     string
	Line     int
	Symbol   string
	Message  string
}

var (
	reMethod      = regexp.MustCompile(`^\s*func\s*\(\s*([A-Za-z_][A-Za-z0-9_]*)\s+[^)]*\)\s*([A-Za-z_][A-Za-z0-9_]*)\s*\(`)
	reFunc        = regexp.MustCompile(`^\s*func\s+([A-Za-z_][A-Za-z0-9_]*)\s*\(`)
	reType        = regexp.MustCompile(`^\s*type\s+([A-Za-z_][A-Za-z0-9_]*)\b`)
	rePackage     = regexp.MustCompile(`^\s*package\s+([a-z_][a-z0-9_]*)\b`)
	reShortDecl   = regexp.MustCompile(`^\s*([A-Za-z_][A-Za-z0-9_]*)\s*:=`)
	reVarDecl     = regexp.MustCompile(`^\s*var\s+([A-Za-z_][A-Za-z0-9_]*)\b`)
	reContainsDep = regexp.MustCompile(`\b(deps|args)\b`)
)

type declaredType struct {
	Name string
	Line int
}

func main() {
	root := flag.String("root", ".", "repository root")
	configPath := flag.String("config", "skills/go-style-guard/config/style_guard_rules.yaml", "base style guard config path")
	userConfigPath := flag.String("user-config", "", "optional user overlay config path")
	projectOverlayPath := flag.String("project-overlay", ".skill-go-style-guard-rules.yaml", "project-local overlay config file name under -root")
	noProjectOverlay := flag.Bool("no-project-overlay", false, "disable loading project-local overlay")
	outputPath := flag.String("out", "", "output report path (markdown)")
	strict := flag.Bool("strict", false, "exit non-zero when issues exist")
	flag.Parse()

	config, err := loadConfig(*configPath)
	if err != nil {
		fmt.Fprintf(os.Stderr, "load config failed: %v\n", err)
		os.Exit(2)
	}
	if config.Naming.Receiver.MaxLen <= 0 {
		config.Naming.Receiver.MaxLen = 3
	}
	overlayConfigPaths := resolveOverlayPaths(*root, *projectOverlayPath, *userConfigPath, *noProjectOverlay)
	for _, overlayPath := range overlayConfigPaths {
		overlayConfig, overlayErr := loadOverlayConfig(overlayPath)
		if overlayErr != nil {
			fmt.Fprintf(os.Stderr, "load overlay config failed: %s: %v\n", overlayPath, overlayErr)
			os.Exit(2)
		}
		applyOverlay(&config, overlayConfig)
	}

	files, err := collectGoFiles(*root, config)
	if err != nil {
		fmt.Fprintf(os.Stderr, "collect go files failed: %v\n", err)
		os.Exit(2)
	}

	var issues []Issue
	for _, file := range files {
		fileIssues, scanErr := scanFile(*root, file, config)
		if scanErr != nil {
			issues = append(issues, Issue{
				Severity: "error",
				Rule:     "scan_failed",
				File:     relPath(*root, file),
				Line:     1,
				Symbol:   "",
				Message:  scanErr.Error(),
			})
			continue
		}
		issues = append(issues, fileIssues...)
	}

	sort.Slice(issues, func(i, j int) bool {
		if issues[i].File != issues[j].File {
			return issues[i].File < issues[j].File
		}
		if issues[i].Line != issues[j].Line {
			return issues[i].Line < issues[j].Line
		}
		return issues[i].Rule < issues[j].Rule
	})

	report := renderMarkdownReport(*root, *configPath, overlayConfigPaths, issues)
	if *outputPath == "" {
		fmt.Print(report)
	} else {
		if err := os.WriteFile(*outputPath, []byte(report), 0644); err != nil {
			fmt.Fprintf(os.Stderr, "write report failed: %v\n", err)
			os.Exit(2)
		}
		fmt.Printf("report written: %s\n", *outputPath)
	}

	if *strict && len(issues) > 0 {
		os.Exit(1)
	}
}

func loadConfig(path string) (Config, error) {
	content, err := os.ReadFile(path)
	if err != nil {
		return Config{}, err
	}
	var config Config
	if err := yaml.Unmarshal(content, &config); err != nil {
		return Config{}, err
	}
	return config, nil
}

func loadOverlayConfig(path string) (OverlayConfig, error) {
	content, err := os.ReadFile(path)
	if err != nil {
		return OverlayConfig{}, err
	}
	var overlayConfig OverlayConfig
	if err := yaml.Unmarshal(content, &overlayConfig); err != nil {
		return OverlayConfig{}, err
	}
	return overlayConfig, nil
}

func resolveOverlayPaths(root, projectOverlayPath, userConfigPath string, disableProjectOverlay bool) []string {
	var overlayPaths []string
	if !disableProjectOverlay {
		if projectOverlayPath != "" {
			candidatePath := filepath.Join(root, projectOverlayPath)
			if fileExists(candidatePath) {
				overlayPaths = append(overlayPaths, candidatePath)
			}
		}
	}
	if userConfigPath != "" && !containsPath(overlayPaths, userConfigPath) {
		overlayPaths = append(overlayPaths, userConfigPath)
	}
	return overlayPaths
}

func fileExists(path string) bool {
	fileInfo, err := os.Stat(path)
	return err == nil && !fileInfo.IsDir()
}

func containsPath(paths []string, targetPath string) bool {
	for _, path := range paths {
		if filepath.Clean(path) == filepath.Clean(targetPath) {
			return true
		}
	}
	return false
}

func applyOverlay(config *Config, overlayConfig OverlayConfig) {
	if overlayConfig.Scope != nil {
		if overlayConfig.Scope.IncludePaths != nil {
			config.Scope.IncludePaths = mergeList(config.Scope.IncludePaths, overlayConfig.Scope.IncludePaths)
		}
		if overlayConfig.Scope.ExcludePathContains != nil {
			config.Scope.ExcludePathContains = mergeList(config.Scope.ExcludePathContains, overlayConfig.Scope.ExcludePathContains)
		}
		if overlayConfig.Scope.ExcludeFileSuffixes != nil {
			config.Scope.ExcludeFileSuffixes = mergeList(config.Scope.ExcludeFileSuffixes, overlayConfig.Scope.ExcludeFileSuffixes)
		}
	}

	if overlayConfig.Naming != nil {
		if overlayConfig.Naming.Receiver != nil {
			if overlayConfig.Naming.Receiver.MaxLen != nil {
				config.Naming.Receiver.MaxLen = *overlayConfig.Naming.Receiver.MaxLen
			}
			if overlayConfig.Naming.Receiver.Whitelist != nil {
				config.Naming.Receiver.Whitelist = mergeList(config.Naming.Receiver.Whitelist, overlayConfig.Naming.Receiver.Whitelist)
			}
			if overlayConfig.Naming.Receiver.BlacklistTokens != nil {
				config.Naming.Receiver.BlacklistTokens = mergeList(config.Naming.Receiver.BlacklistTokens, overlayConfig.Naming.Receiver.BlacklistTokens)
			}
		}

		if overlayConfig.Naming.GenericNameBlacklist != nil {
			config.Naming.GenericNameBlacklist = mergeList(config.Naming.GenericNameBlacklist, overlayConfig.Naming.GenericNameBlacklist)
		}
		if overlayConfig.Naming.Symbol != nil {
			if overlayConfig.Naming.Symbol.BlacklistTokens != nil {
				config.Naming.Symbol.BlacklistTokens = mergeList(config.Naming.Symbol.BlacklistTokens, overlayConfig.Naming.Symbol.BlacklistTokens)
			}
			if overlayConfig.Naming.Symbol.ShortTokenWhitelist != nil {
				config.Naming.Symbol.ShortTokenWhitelist = mergeList(config.Naming.Symbol.ShortTokenWhitelist, overlayConfig.Naming.Symbol.ShortTokenWhitelist)
			}
		}
		if overlayConfig.Naming.Local != nil {
			if overlayConfig.Naming.Local.ShortNameWhitelist != nil {
				config.Naming.Local.ShortNameWhitelist = mergeList(config.Naming.Local.ShortNameWhitelist, overlayConfig.Naming.Local.ShortNameWhitelist)
			}
		}
	}

	if overlayConfig.Scheduler != nil {
		if overlayConfig.Scheduler.AllowPathContains != nil {
			config.Scheduler.AllowPathContains = mergeList(config.Scheduler.AllowPathContains, overlayConfig.Scheduler.AllowPathContains)
		}
	}
}

func mergeList(base []string, overlay []string) []string {
	result := append([]string{}, base...)
	for _, item := range overlay {
		trimmed := strings.TrimSpace(item)
		if trimmed == "" {
			continue
		}
		if strings.HasPrefix(trimmed, "-") {
			removeItem := strings.TrimSpace(strings.TrimPrefix(trimmed, "-"))
			if removeItem == "" {
				continue
			}
			result = removeFromList(result, removeItem)
			continue
		}
		if !containsIgnoreCase(result, trimmed) {
			result = append(result, trimmed)
		}
	}
	return result
}

func removeFromList(list []string, item string) []string {
	var result []string
	for _, existingItem := range list {
		if strings.EqualFold(existingItem, item) {
			continue
		}
		result = append(result, existingItem)
	}
	return result
}

func containsIgnoreCase(list []string, item string) bool {
	for _, existingItem := range list {
		if strings.EqualFold(existingItem, item) {
			return true
		}
	}
	return false
}

func collectGoFiles(root string, config Config) ([]string, error) {
	var includeRoots []string
	if len(config.Scope.IncludePaths) == 0 {
		includeRoots = append(includeRoots, root)
	} else {
		for _, includePath := range config.Scope.IncludePaths {
			includeRoots = append(includeRoots, filepath.Join(root, includePath))
		}
	}

	var files []string
	for _, includeRoot := range includeRoots {
		if _, err := os.Stat(includeRoot); err != nil {
			continue
		}
		err := filepath.WalkDir(includeRoot, func(path string, entry fs.DirEntry, walkErr error) error {
			if walkErr != nil {
				return walkErr
			}
			if entry.IsDir() {
				if shouldSkipPath(path, config.Scope.ExcludePathContains) {
					return filepath.SkipDir
				}
				return nil
			}
			if !strings.HasSuffix(path, ".go") {
				return nil
			}
			if shouldSkipPath(path, config.Scope.ExcludePathContains) {
				return nil
			}
			if hasAnySuffix(path, config.Scope.ExcludeFileSuffixes) {
				return nil
			}
			files = append(files, path)
			return nil
		})
		if err != nil {
			return nil, err
		}
	}
	return files, nil
}

func scanFile(root, path string, config Config) ([]Issue, error) {
	content, err := os.ReadFile(path)
	if err != nil {
		return nil, err
	}

	relativeFilePath := relPath(root, path)
	fileStem := strings.TrimSuffix(filepath.Base(path), ".go")
	fileAllowedForScheduler := shouldSkipPath(path, config.Scheduler.AllowPathContains)
	receiverWhitelist := toSet(config.Naming.Receiver.Whitelist)
	receiverBlacklistTokens := toSet(config.Naming.Receiver.BlacklistTokens)
	genericNameBlacklist := toSet(config.Naming.GenericNameBlacklist)
	symbolBlacklistTokens := toSet(config.Naming.Symbol.BlacklistTokens)
	symbolTokenWhitelist := toSet(config.Naming.Symbol.ShortTokenWhitelist)
	localShortNameWhitelist := toSet(config.Naming.Local.ShortNameWhitelist)

	var issues []Issue
	var packageName string
	packageLine := 1
	var declaredTypes []declaredType

	scanner := bufio.NewScanner(bytes.NewReader(content))
	lineNo := 0
	for scanner.Scan() {
		lineNo++
		line := scanner.Text()
		trimmed := strings.TrimSpace(line)
		if strings.HasPrefix(trimmed, "//") {
			continue
		}

		if packageMatch := rePackage.FindStringSubmatch(line); len(packageMatch) == 2 && packageName == "" {
			packageName = packageMatch[1]
			packageLine = lineNo
		}

		if methodMatch := reMethod.FindStringSubmatch(line); len(methodMatch) == 3 {
			receiverName := methodMatch[1]
			methodName := methodMatch[2]

			if len(receiverName) <= config.Naming.Receiver.MaxLen && !receiverWhitelist[strings.ToLower(receiverName)] {
				issues = append(issues, Issue{
					Severity: "warning",
					Rule:     "receiver_too_short",
					File:     relativeFilePath,
					Line:     lineNo,
					Symbol:   receiverName,
					Message:  fmt.Sprintf("receiver length is <= %d and not in whitelist", config.Naming.Receiver.MaxLen),
				})
			}
			for _, token := range splitIdentifierTokens(receiverName) {
				if receiverBlacklistTokens[token] {
					issues = append(issues, Issue{
						Severity: "error",
						Rule:     "receiver_blacklist_token",
						File:     relativeFilePath,
						Line:     lineNo,
						Symbol:   receiverName,
						Message:  fmt.Sprintf("receiver contains blacklisted token %q", token),
					})
				}
			}

			if genericNameBlacklist[strings.ToLower(receiverName)] {
				issues = append(issues, Issue{
					Severity: "error",
					Rule:     "receiver_generic_name",
					File:     relativeFilePath,
					Line:     lineNo,
					Symbol:   receiverName,
					Message:  "receiver uses a banned generic name",
				})
			}
			issues = append(issues, analyzeSymbolName(relativeFilePath, lineNo, methodName, "method_name", genericNameBlacklist, symbolBlacklistTokens, symbolTokenWhitelist)...)
			continue
		}

		if functionMatch := reFunc.FindStringSubmatch(line); len(functionMatch) == 2 {
			functionName := functionMatch[1]
			issues = append(issues, analyzeSymbolName(relativeFilePath, lineNo, functionName, "function_name", genericNameBlacklist, symbolBlacklistTokens, symbolTokenWhitelist)...)
		}

		if typeMatch := reType.FindStringSubmatch(line); len(typeMatch) == 2 {
			typeName := typeMatch[1]
			declaredTypes = append(declaredTypes, declaredType{
				Name: typeName,
				Line: lineNo,
			})
			issues = append(issues, analyzeSymbolName(relativeFilePath, lineNo, typeName, "type_name", genericNameBlacklist, symbolBlacklistTokens, symbolTokenWhitelist)...)
		}

		if localMatch := reShortDecl.FindStringSubmatch(line); len(localMatch) == 2 {
			localName := localMatch[1]
			if len(localName) == 1 && !localShortNameWhitelist[localName] {
				issues = append(issues, Issue{
					Severity: "warning",
					Rule:     "local_var_too_short",
					File:     relativeFilePath,
					Line:     lineNo,
					Symbol:   localName,
					Message:  "local variable is single-letter and not in whitelist",
				})
			}
		}

		if localVarMatch := reVarDecl.FindStringSubmatch(line); len(localVarMatch) == 2 {
			localName := localVarMatch[1]
			if len(localName) == 1 && !localShortNameWhitelist[localName] {
				issues = append(issues, Issue{
					Severity: "warning",
					Rule:     "local_var_too_short",
					File:     relativeFilePath,
					Line:     lineNo,
					Symbol:   localName,
					Message:  "var declaration uses single-letter name not in whitelist",
				})
			}
		}

		if reContainsDep.MatchString(line) {
			for _, match := range reContainsDep.FindAllString(line, -1) {
				if genericNameBlacklist[strings.ToLower(match)] {
					issues = append(issues, Issue{
						Severity: "warning",
						Rule:     "generic_name_candidate",
						File:     relativeFilePath,
						Line:     lineNo,
						Symbol:   match,
						Message:  "candidate generic token in code, verify if this is a semantic name",
					})
				}
			}
		}

		if !fileAllowedForScheduler {
			switch {
			case strings.Contains(line, "time.Sleep("):
				issues = append(issues, Issue{
					Severity: "error",
					Rule:     "sleep_in_business_file",
					File:     relativeFilePath,
					Line:     lineNo,
					Symbol:   "time.Sleep",
					Message:  "sleep call in non-scheduler path",
				})
			case strings.Contains(line, "time.NewTicker("):
				issues = append(issues, Issue{
					Severity: "error",
					Rule:     "ticker_in_business_file",
					File:     relativeFilePath,
					Line:     lineNo,
					Symbol:   "time.NewTicker",
					Message:  "ticker created in non-scheduler path",
				})
			case strings.Contains(trimmed, "for {"):
				issues = append(issues, Issue{
					Severity: "warning",
					Rule:     "infinite_loop_candidate",
					File:     relativeFilePath,
					Line:     lineNo,
					Symbol:   "for",
					Message:  "infinite loop candidate in non-scheduler path",
				})
			}
		}
	}
	if err := scanner.Err(); err != nil {
		return nil, err
	}
	issues = append(issues, analyzePackageName(relativeFilePath, packageLine, packageName, genericNameBlacklist, symbolBlacklistTokens)...)
	issues = append(issues, analyzeTypeFileNameConsistency(path, relativeFilePath, fileStem, declaredTypes)...)
	return issues, nil
}

func analyzePackageName(file string, line int, packageName string, genericNameBlacklist, symbolBlacklistTokens map[string]bool) []Issue {
	if packageName == "" {
		return nil
	}

	blacklistTokens := mergeTokenSets(genericNameBlacklist, symbolBlacklistTokens)
	var sortedTokens []string
	for token := range blacklistTokens {
		sortedTokens = append(sortedTokens, token)
	}
	sort.Strings(sortedTokens)

	var issues []Issue
	for _, token := range sortedTokens {
		if token != "" && strings.Contains(packageName, token) {
			issues = append(issues, Issue{
				Severity: "warning",
				Rule:     "package_name_blacklist_token",
				File:     file,
				Line:     line,
				Symbol:   packageName,
				Message:  fmt.Sprintf("package name contains blacklisted token %q, verify rename sync after type migration", token),
			})
		}
	}
	return issues
}

func analyzeTypeFileNameConsistency(path, relativeFilePath, fileStem string, declaredTypes []declaredType) []Issue {
	primaryType, hasPrimaryType := pickPrimaryType(declaredTypes)
	if !hasPrimaryType {
		return nil
	}

	expectedStem := identifierToSnake(primaryType.Name)
	if expectedStem == "" || expectedStem == fileStem {
		return nil
	}
	if !isLikelyTypeDerivedFile(fileStem, expectedStem) {
		return nil
	}

	var issues []Issue
	issues = append(issues, Issue{
		Severity: "warning",
		Rule:     "type_file_name_out_of_sync",
		File:     relativeFilePath,
		Line:     primaryType.Line,
		Symbol:   primaryType.Name,
		Message:  fmt.Sprintf("file name %q is out of sync with type %q, expected %q", fileStem+".go", primaryType.Name, expectedStem+".go"),
	})

	currentTestPath := filepath.Join(filepath.Dir(path), fileStem+"_test.go")
	expectedTestPath := filepath.Join(filepath.Dir(path), expectedStem+"_test.go")
	if fileExists(currentTestPath) && !fileExists(expectedTestPath) {
		issues = append(issues, Issue{
			Severity: "warning",
			Rule:     "type_test_file_name_out_of_sync",
			File:     relativeFilePath,
			Line:     primaryType.Line,
			Symbol:   primaryType.Name,
			Message:  fmt.Sprintf("test file %q likely needs rename to %q", filepath.Base(currentTestPath), filepath.Base(expectedTestPath)),
		})
	}
	return issues
}

func pickPrimaryType(declaredTypes []declaredType) (declaredType, bool) {
	if len(declaredTypes) == 0 {
		return declaredType{}, false
	}

	for _, item := range declaredTypes {
		if isExportedIdentifier(item.Name) {
			return item, true
		}
	}
	return declaredTypes[0], true
}

func isExportedIdentifier(value string) bool {
	if value == "" {
		return false
	}
	firstRune := []rune(value)[0]
	return unicode.IsUpper(firstRune)
}

func identifierToSnake(identifier string) string {
	return strings.Join(splitIdentifierTokens(identifier), "_")
}

func isLikelyTypeDerivedFile(fileStem, expectedStem string) bool {
	fileTokens := normalizeStemTokens(fileStem)
	expectedTokens := normalizeStemTokens(expectedStem)
	if len(fileTokens) < 2 || len(expectedTokens) < 2 {
		return false
	}

	overlap := sharedTokenCount(fileTokens, expectedTokens)
	maxLen := len(fileTokens)
	if len(expectedTokens) > maxLen {
		maxLen = len(expectedTokens)
	}
	return overlap*2 >= maxLen
}

func normalizeStemTokens(stem string) []string {
	var tokens []string
	for _, token := range strings.Split(stem, "_") {
		trimmed := strings.ToLower(strings.TrimSpace(token))
		if trimmed == "" {
			continue
		}
		tokens = append(tokens, trimmed)
	}
	return tokens
}

func sharedTokenCount(left, right []string) int {
	leftSet := make(map[string]struct{}, len(left))
	for _, token := range left {
		leftSet[token] = struct{}{}
	}

	count := 0
	seen := make(map[string]struct{}, len(right))
	for _, token := range right {
		if _, duplicated := seen[token]; duplicated {
			continue
		}
		seen[token] = struct{}{}
		if _, exists := leftSet[token]; exists {
			count++
		}
	}
	return count
}

func mergeTokenSets(first, second map[string]bool) map[string]bool {
	merged := make(map[string]bool, len(first)+len(second))
	for token := range first {
		merged[token] = true
	}
	for token := range second {
		merged[token] = true
	}
	return merged
}

func analyzeSymbolName(file string, line int, symbolName, symbolKind string, genericNameBlacklist, symbolBlacklistTokens, tokenWhitelist map[string]bool) []Issue {
	var issues []Issue
	lowerName := strings.ToLower(symbolName)
	if genericNameBlacklist[lowerName] {
		issues = append(issues, Issue{
			Severity: "error",
			Rule:     symbolKind + "_generic_name",
			File:     file,
			Line:     line,
			Symbol:   symbolName,
			Message:  "symbol uses banned generic name",
		})
	}
	for _, token := range splitIdentifierTokens(symbolName) {
		if symbolBlacklistTokens[token] {
			issues = append(issues, Issue{
				Severity: "error",
				Rule:     symbolKind + "_blacklist_token",
				File:     file,
				Line:     line,
				Symbol:   symbolName,
				Message:  fmt.Sprintf("symbol contains blacklisted token %q", token),
			})
		}
		if len(token) <= 3 && !tokenWhitelist[token] {
			issues = append(issues, Issue{
				Severity: "info",
				Rule:     symbolKind + "_short_token",
				File:     file,
				Line:     line,
				Symbol:   symbolName,
				Message:  fmt.Sprintf("symbol token %q length <= 3, verify readability", token),
			})
		}
	}
	return issues
}

func splitIdentifierTokens(identifier string) []string {
	var tokens []string
	runes := []rune(identifier)
	if len(runes) == 0 {
		return tokens
	}

	start := 0
	for index := 1; index < len(runes); index++ {
		current := runes[index]
		previous := runes[index-1]
		var next rune
		if index+1 < len(runes) {
			next = runes[index+1]
		}
		if current == '_' || current == '-' {
			appendToken(&tokens, runes[start:index])
			start = index + 1
			continue
		}

		boundary := false
		if unicode.IsLower(previous) && unicode.IsUpper(current) {
			boundary = true
		}
		// Keep alnum tokens like md5/sha256/i18n/s5 as one token.
		// Split at digit -> Upper only to preserve CamelCase boundaries such as k2Default.
		if unicode.IsDigit(previous) && unicode.IsUpper(current) {
			boundary = true
		}
		if unicode.IsUpper(previous) && unicode.IsUpper(current) && next != 0 && unicode.IsLower(next) {
			boundary = true
		}
		if boundary {
			appendToken(&tokens, runes[start:index])
			start = index
		}
	}
	appendToken(&tokens, runes[start:])
	return tokens
}

func appendToken(tokens *[]string, runes []rune) {
	if len(runes) == 0 {
		return
	}
	token := strings.ToLower(strings.TrimSpace(string(runes)))
	if token == "" {
		return
	}
	*tokens = append(*tokens, token)
}

func renderMarkdownReport(root, configPath string, overlayConfigPaths []string, issues []Issue) string {
	var builder strings.Builder
	builder.WriteString("# Go Style Guard Report\n\n")
	builder.WriteString(fmt.Sprintf("- GeneratedAt: %s\n", time.Now().Format(time.RFC3339)))
	builder.WriteString(fmt.Sprintf("- Root: `%s`\n", root))
	builder.WriteString(fmt.Sprintf("- Config: `%s`\n", configPath))
	if len(overlayConfigPaths) > 0 {
		builder.WriteString(fmt.Sprintf("- OverlayConfigs: `%s`\n", strings.Join(overlayConfigPaths, ", ")))
	}
	builder.WriteString(fmt.Sprintf("- TotalIssues: `%d`\n\n", len(issues)))

	if len(issues) == 0 {
		builder.WriteString("No issues found.\n")
		return builder.String()
	}

	builder.WriteString("## Summary\n\n")
	summary := make(map[string]int)
	severityCount := make(map[string]int)
	for _, issue := range issues {
		summary[issue.Rule]++
		severityCount[issue.Severity]++
	}

	builder.WriteString(fmt.Sprintf("- errors: `%d`\n", severityCount["error"]))
	builder.WriteString(fmt.Sprintf("- warnings: `%d`\n", severityCount["warning"]))
	builder.WriteString(fmt.Sprintf("- infos: `%d`\n\n", severityCount["info"]))

	var rules []string
	for rule := range summary {
		rules = append(rules, rule)
	}
	sort.Strings(rules)
	for _, rule := range rules {
		builder.WriteString(fmt.Sprintf("- %s: `%d`\n", rule, summary[rule]))
	}

	builder.WriteString("\n## Message Aggregation\n\n")
	builder.WriteString("| Rule | Message | Count | Symbols |\n")
	builder.WriteString("| --- | --- | ---: | --- |\n")
	for _, aggregated := range aggregateByMessage(issues) {
		builder.WriteString(fmt.Sprintf("| %s | %s | %d | %s |\n",
			escapeCell(aggregated.Rule),
			escapeCell(aggregated.Message),
			aggregated.Count,
			escapeCell(strings.Join(aggregated.Symbols, ", ")),
		))
	}

	builder.WriteString("\n## Details\n\n")
	builder.WriteString("| Severity | Rule | File | Line | Symbol | Message |\n")
	builder.WriteString("| --- | --- | --- | ---: | --- | --- |\n")
	for _, issue := range issues {
		builder.WriteString(fmt.Sprintf("| %s | %s | %s | %d | %s | %s |\n",
			escapeCell(issue.Severity),
			escapeCell(issue.Rule),
			escapeCell(issue.File),
			issue.Line,
			escapeCell(issue.Symbol),
			escapeCell(issue.Message),
		))
	}
	return builder.String()
}

type messageAggregate struct {
	Rule    string
	Message string
	Count   int
	Symbols []string
}

func aggregateByMessage(issues []Issue) []messageAggregate {
	type key struct {
		rule    string
		message string
	}
	countMap := make(map[key]int)
	symbolMap := make(map[key]map[string]struct{})
	for _, issue := range issues {
		k := key{
			rule:    issue.Rule,
			message: issue.Message,
		}
		countMap[k]++
		if symbolMap[k] == nil {
			symbolMap[k] = make(map[string]struct{})
		}
		if issue.Symbol != "" {
			symbolMap[k][issue.Symbol] = struct{}{}
		}
	}

	var aggregated []messageAggregate
	for k, count := range countMap {
		var symbols []string
		for symbol := range symbolMap[k] {
			symbols = append(symbols, symbol)
		}
		sort.Strings(symbols)
		aggregated = append(aggregated, messageAggregate{
			Rule:    k.rule,
			Message: k.message,
			Count:   count,
			Symbols: symbols,
		})
	}

	sort.Slice(aggregated, func(i, j int) bool {
		if aggregated[i].Count != aggregated[j].Count {
			return aggregated[i].Count > aggregated[j].Count
		}
		if aggregated[i].Rule != aggregated[j].Rule {
			return aggregated[i].Rule < aggregated[j].Rule
		}
		return aggregated[i].Message < aggregated[j].Message
	})
	return aggregated
}

func escapeCell(value string) string {
	return strings.ReplaceAll(value, "|", "\\|")
}

func toSet(items []string) map[string]bool {
	set := make(map[string]bool, len(items))
	for _, item := range items {
		set[strings.ToLower(strings.TrimSpace(item))] = true
	}
	return set
}

func shouldSkipPath(path string, fragments []string) bool {
	normalized := "/" + filepath.ToSlash(path)
	for _, fragment := range fragments {
		if fragment == "" {
			continue
		}
		pattern := filepath.ToSlash(fragment)
		if strings.Contains(normalized, pattern) {
			return true
		}
	}
	return false
}

func hasAnySuffix(value string, suffixes []string) bool {
	for _, suffix := range suffixes {
		if suffix != "" && strings.HasSuffix(value, suffix) {
			return true
		}
	}
	return false
}

func relPath(root, path string) string {
	relative, err := filepath.Rel(root, path)
	if err != nil {
		return filepath.ToSlash(path)
	}
	return filepath.ToSlash(relative)
}
