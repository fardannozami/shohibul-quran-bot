package parser

import (
	"fmt"
	"regexp"
	"strconv"
	"strings"
)

// ParseResult holds the result of parsing a message
type ParseResult struct {
	IsReport   bool
	Pages      int
	SurahName  string // e.g. "Al-Baqarah" (empty if not surah-based)
	StartAyah  int    // e.g. 1 (0 if not surah-based)
	EndAyah         int    // e.g. 30 (0 if not surah-based)
	ReportType      string // "halaman", "juz", "surah", or "default"
	DurationMinutes int    // e.g. 15 (0 if not specified)
}

// ReportParser handles parsing of chat messages to detect reading activity
type ReportParser struct{}

func NewReportParser() *ReportParser {
	return &ReportParser{}
}

// Parse determines if the message contains a valid report and returns a slice of ParseResult
func (p *ReportParser) Parse(message string) []ParseResult {
	// Must start with alhamdulillah (flexible match)
	alhamdulillahRegex := regexp.MustCompile(`(?i)^#?\s*al[ -]?hamdu?[ -]?l+il+a+h`)
	if !alhamdulillahRegex.MatchString(strings.TrimSpace(message)) {
		return nil
	}

	// 0. Global List Detection
	// If it's a progress log (numbered list), we only parse from the last entry onwards.
	originalMessage := message
	workMsg := strings.ToLower(originalMessage)
	
	// Check for lines starting with "N. ", "N) ", or ranges like "1-10. " or even just "- "
	reListMarker := regexp.MustCompile(`(?m)^[\s\r]*[\d\-\,\*•]+[\.\)]?\s+`)
	markers := reListMarker.FindAllStringIndex(originalMessage, -1)
	
	if len(markers) >= 1 {
		// It's a list or at least has a numbered entry. Take from the last marker onwards.
		lastMarkerStart := markers[len(markers)-1][0]
		workMsg = strings.ToLower(originalMessage[lastMarkerStart:])
	}

	var results []ParseResult

	// 1. Try surah range (e.g. Al-Ashr - An-Nas)
	rangeResults := p.extractSurahRange(&workMsg)
	if len(rangeResults) > 0 {
		results = append(results, rangeResults...)
	}

	// 2. Try surah + ayah (individual surahs)
	surahResults := p.extractSurahAyah(&workMsg)
	if len(surahResults) > 0 {
		results = append(results, surahResults...)
	}

	// 2. Try juz (can have multiple)
	juzResults := p.extractJuz(&workMsg)
	if len(juzResults) > 0 {
		results = append(results, juzResults...)
	}

	// 3. Try lembar
	if sheets := p.extractLembar(&workMsg); sheets > 0 {
		results = append(results, ParseResult{IsReport: true, Pages: sheets * 2, ReportType: "lembar"})
	}

	// 4. Try halaman
	if pages := p.extractPages(&workMsg); pages > 0 {
		results = append(results, ParseResult{IsReport: true, Pages: pages, ReportType: "halaman"})
	}

	// 5. Default: assume 1 page if alhamdulillah detected but no specific info found
	if len(results) == 0 {
		results = append(results, ParseResult{IsReport: true, Pages: 1, ReportType: "default"})
	}

	// 6. Extract duration globally
	duration := p.extractDuration(&workMsg)
	if duration > 0 && len(results) > 0 {
		for i := range results {
			results[i].DurationMinutes = duration
		}
	}

	return results
}

// ParseCompat is a backward-compatible wrapper returning (bool, int)
// If multiple results, it returns the total pages.
func (p *ReportParser) ParseCompat(message string) (bool, int) {
	results := p.Parse(message)
	if len(results) == 0 {
		return false, 0
	}
	totalPages := 0
	for _, r := range results {
		totalPages += r.Pages
	}
	return true, totalPages
}

func (p *ReportParser) extractSurahRange(message *string) []ParseResult {
	// Pattern for range separators. Require at least one space around hyphen.
	sepPattern := `\s+(-+|sampai|sd|s/d|ke|dari)\s+`
	re := regexp.MustCompile(sepPattern)
	
	var results []ParseResult
	
	// Use FindAllStringIndex to avoid infinite loop when we skip masking
	matches := re.FindAllStringIndex(*message, -1)
	
	// Process matches in reverse to avoid offset issues if we mask
	for i := len(matches) - 1; i >= 0; i-- {
		loc := matches[i]
		beforePart := (*message)[:loc[0]]
		afterPart := (*message)[loc[1]:]

		wordsBefore := strings.Fields(beforePart)
		wordsAfter := strings.Fields(afterPart)

		s1, s1StartAyah, s1Len := 0, 1, 0
		// Surah 1 ends right before the separator, optionally followed by
		// "[ayat] N" (e.g. "al baqoroh ayat 200"). Strip that suffix first.
		nameBefore := wordsBefore
		suffixLen := 0
		if n := len(nameBefore); n > 1 {
			if ay, err := strconv.Atoi(nameBefore[n-1]); err == nil {
				nameBefore = nameBefore[:n-1]
				suffixLen = 1
				if m := len(nameBefore); m > 1 && nameBefore[m-1] == "ayat" {
					nameBefore = nameBefore[:m-1]
					suffixLen = 2
				}
				s1StartAyah = ay
			}
		}
		for j := 1; j <= 4 && j <= len(nameBefore); j++ {
			candidate := strings.Join(nameBefore[len(nameBefore)-j:], " ")
			if num := FindSurahNumber(candidate); num > 0 {
				s1 = num
				s1Len = j + suffixLen
				break
			}
		}

		s2, s2EndAyah, s2Len := 0, 0, 0
		// Surah 2 starts right after the separator. Collect name words up to an
		// ayah number / "ayat" / filler word and try the longest candidate
		// first, so "ali imron" wins over the prefix match "ali" (Al-Isra').
		nameEnd := 0
		for nameEnd < len(wordsAfter) && nameEnd < 4 && !isRangeNameStop(wordsAfter[nameEnd]) {
			nameEnd++
			// Trailing punctuation ("an-nas,") ends the name after this word.
			if strings.ContainsAny(wordsAfter[nameEnd-1], ".,!?;:") {
				break
			}
		}
		for j := nameEnd; j >= 1; j-- {
			candidate := strings.Join(wordsAfter[:j], " ")
			if num := FindSurahNumber(candidate); num > 0 {
				s2 = num
				s2Len = j
				s2EndAyah = getSurahMaxAyahs(num)

				// Look ahead for "ayat N" or just "N"
				if len(wordsAfter) > j {
					if strings.ToLower(wordsAfter[j]) == "ayat" && len(wordsAfter) > j+1 {
						if ay, err := strconv.Atoi(strings.Trim(wordsAfter[j+1], ".,!?;:")); err == nil {
							s2EndAyah = ay
							s2Len = j + 2
						}
					} else if ay, err := strconv.Atoi(strings.Trim(wordsAfter[j], ".,!?;:")); err == nil {
						s2EndAyah = ay
						s2Len = j + 1
					}
				}
				break
			}
		}

		if s1 <= 0 || s2 <= 0 || (s2 < s1 && s2 != 0) {
			continue
		}

		if maxAyah := getSurahMaxAyahs(s1); s1StartAyah > maxAyah {
			s1StartAyah = maxAyah
		}
		if maxAyah := getSurahMaxAyahs(s2); s2EndAyah > maxAyah {
			s2EndAyah = maxAyah
		}

		startPage := getAyahPage(s1, s1StartAyah)
		endPage := getAyahPage(s2, s2EndAyah)
		
		pages := 1
		if startPage > 0 && endPage > 0 {
			pages = endPage - startPage + 1
			if pages < 1 { pages = 1 }
		}

		formatName := func(sNum int, aNum int, isEnd bool) string {
			name := GetSurahName(sNum)
			if aNum > 1 || (isEnd && aNum < getSurahMaxAyahs(sNum)) {
				return fmt.Sprintf("%s ayat %d", name, aNum)
			}
			return name
		}

		surahName := fmt.Sprintf("%s - %s", formatName(s1, s1StartAyah, false), formatName(s2, s2EndAyah, true))

		results = append(results, ParseResult{
			IsReport:   true,
			Pages:      pages,
			SurahName:  surahName,
			ReportType: "surah",
		})

		// Mask the match
		s1Text := strings.Join(wordsBefore[len(wordsBefore)-s1Len:], " ")
		idx1 := strings.LastIndex(beforePart, s1Text)
		
		endWords := wordsAfter[:s2Len]
		lastWordInMatch := endWords[len(endWords)-1]
		searchOffset := 0
		for _, w := range endWords[:len(endWords)-1] {
			if pos := strings.Index(afterPart[searchOffset:], w); pos != -1 {
				searchOffset += pos + len(w)
			}
		}
		idxOfLastWord := strings.Index(afterPart[searchOffset:], lastWordInMatch)
		
		if idx1 != -1 && idxOfLastWord != -1 {
			totalMatchStart := idx1
			totalMatchEnd := loc[1] + searchOffset + idxOfLastWord + len(lastWordInMatch)
			*message = (*message)[:totalMatchStart] + strings.Repeat(" ", totalMatchEnd-totalMatchStart) + (*message)[totalMatchEnd:]
		} else {
			*message = (*message)[:loc[0]] + strings.Repeat(" ", loc[1]-loc[0]) + (*message)[loc[1]:]
		}
	}
	return results
}

// isRangeNameStop reports whether word ends the surah name after a range
// separator (ayah numbers, "ayat", units and common filler words).
func isRangeNameStop(word string) bool {
	if _, err := strconv.Atoi(strings.Trim(word, ".,!?;:")); err == nil {
		return true
	}
	switch strings.Trim(word, ".,!?;:") {
	case "ayat", "dan", "serta", "hari", "ini", "tadi", "malam", "selama",
		"juz", "halaman", "hal", "hlm", "lembar", "lbr", "menit", "jam":
		return true
	}
	return false
}

func (p *ReportParser) extractPages(message *string) int {
	total := 0
	patterns := []string{
		`(?i)(?:halaman|hal|hlm)\s*(\d+)\s*(?:-+|s/d|sampai|sd|ke|dari)\s*(\d+)`,
		`(?i)(\d+)\s*(?:-+|s/d|sampai|sd|ke|dari)\s*(\d+)\s*(?:halaman|hal|hlm)`,
		`(\d+)/(\d+)\s*(?:halaman|hal|hlm)\b`,
		`(\d+(?:\.\d+)?)\s*(?:halaman|hal|hlm)\b`,
		`\b(?:halaman|hal|hlm)\s*(\d+(?:\.\d+)?)`,
	}

	for i, pattern := range patterns {
		re := regexp.MustCompile(pattern)
		matches := re.FindAllStringSubmatchIndex(*message, -1)
		for _, loc := range matches {
			match := (*message)[loc[0]:loc[1]]
			// Check if already masked
			if strings.TrimSpace(match) == "" {
				continue
			}

			if strings.Contains(pattern, `(\d+)/(\d+)`) {
				num, _ := strconv.ParseFloat((*message)[loc[2]:loc[3]], 64)
				den, _ := strconv.ParseFloat((*message)[loc[4]:loc[5]], 64)
				if den > 0 {
					total += int(num / den)
				}
			} else if strings.Contains(pattern, `(\d+)\s*(?:-+|s/d|sampai|sd|ke|dari)\s*(\d+)`) {
				start, _ := strconv.Atoi((*message)[loc[2]:loc[3]])
				end, _ := strconv.Atoi((*message)[loc[4]:loc[5]])
				if end >= start {
					total += end - start + 1
				}
			} else {
				if val, err := strconv.ParseFloat((*message)[loc[2]:loc[3]], 64); err == nil {
					if i == 4 { // "halaman <number>" specifically refers to 1 page
						total += 1
					} else {
						total += int(val)
					}
				}
			}
			*message = (*message)[:loc[0]] + strings.Repeat(" ", loc[1]-loc[0]) + (*message)[loc[1]:]
		}
	}
	return total
}

func (p *ReportParser) extractLembar(message *string) int {
	total := 0
	patterns := []string{
		`(?i)(?:lembar|lbr)\s*(\d+)\s*(?:-+|s/d|sampai|sd|ke|dari)\s*(\d+)`,
		`(?i)(\d+)\s*(?:-+|s/d|sampai|sd|ke|dari)\s*(\d+)\s*(?:lembar|lbr)`,
		`(\d+)/(\d+)\s*(?:lembar|lbr)\b`,
		`(\d+(?:\.\d+)?)\s*(?:lembar|lbr)\b`,
		`\b(?:lembar|lbr)\s*(\d+(?:\.\d+)?)`,
	}

	for i, pattern := range patterns {
		re := regexp.MustCompile(pattern)
		matches := re.FindAllStringSubmatchIndex(*message, -1)
		for _, loc := range matches {
			match := (*message)[loc[0]:loc[1]]
			// Check if already masked
			if strings.TrimSpace(match) == "" {
				continue
			}

			if strings.Contains(pattern, `(\d+)/(\d+)`) {
				num, _ := strconv.ParseFloat((*message)[loc[2]:loc[3]], 64)
				den, _ := strconv.ParseFloat((*message)[loc[4]:loc[5]], 64)
				if den > 0 {
					total += int(num / den)
				}
			} else if strings.Contains(pattern, `(\d+)\s*(?:-+|s/d|sampai|sd|ke|dari)\s*(\d+)`) {
				start, _ := strconv.Atoi((*message)[loc[2]:loc[3]])
				end, _ := strconv.Atoi((*message)[loc[4]:loc[5]])
				if end >= start {
					total += end - start + 1
				}
			} else {
				if val, err := strconv.ParseFloat((*message)[loc[2]:loc[3]], 64); err == nil {
					if i == 4 { // "lembar <number>" specifically refers to 1 sheet
						total += 1
					} else {
						total += int(val)
					}
				}
			}
			*message = (*message)[:loc[0]] + strings.Repeat(" ", loc[1]-loc[0]) + (*message)[loc[1]:]
		}
	}
	return total
}

func (p *ReportParser) extractJuz(message *string) []ParseResult {
	var results []ParseResult
	patterns := []string{
		`(?i)juz\s*(\d+)\s*(?:-+|s/d|sampai|sd|ke|dari)\s*(\d+)`,
		`(\d+)/(\d+)\s*juz\b`,
		`(\d+(?:\.\d+)?)\s*juz\b`,
		`(?i)\bjuz\s*(\d+(?:(?:[,\s]+)\d+)*)`,
	}

	workMsg := *message
	for _, pattern := range patterns {
		re := regexp.MustCompile(pattern)
		matches := re.FindAllStringSubmatchIndex(workMsg, -1)
		for _, loc := range matches {
			if strings.TrimSpace(workMsg[loc[0]:loc[1]]) == "" {
				continue
			}

			if strings.Contains(pattern, `\bjuz\s*(\d+`) {
				rawNums := workMsg[loc[2]:loc[3]]
				sep := regexp.MustCompile(`[,\s]+`)
				parts := sep.Split(rawNums, -1)
				for _, part := range parts {
					if part == "" {
						continue
					}
					if _, err := strconv.Atoi(part); err == nil {
						results = append(results, ParseResult{IsReport: true, Pages: 20, ReportType: "juz"})
					}
				}
			} else if strings.Contains(pattern, `(\d+)/(\d+)`) {
				num, _ := strconv.ParseFloat(workMsg[loc[2]:loc[3]], 64)
				den, _ := strconv.ParseFloat(workMsg[loc[4]:loc[5]], 64)
				if den > 0 {
					results = append(results, ParseResult{IsReport: true, Pages: int(num / den * 20), ReportType: "juz"})
				}
			} else if strings.Contains(pattern, `(\d+)\s*(?:-+|s/d|sampai|sd|ke|dari)\s*(\d+)`) {
				start, _ := strconv.Atoi(workMsg[loc[2]:loc[3]])
				end, _ := strconv.Atoi(workMsg[loc[4]:loc[5]])
				if end > 0 && start > 0 {
					if end < start {
						// crossover: Juz 30-3 means 30, 1, 2, 3
						numJuz := (30 - start + 1) + end
						results = append(results, ParseResult{IsReport: true, Pages: numJuz * 20, ReportType: "juz"})
					} else {
						results = append(results, ParseResult{IsReport: true, Pages: (end - start + 1) * 20, ReportType: "juz"})
					}
				}
			} else if strings.Contains(pattern, `(\d+(?:\.\d+)?)\s*juz\b`) {
				if val, err := strconv.ParseFloat(workMsg[loc[2]:loc[3]], 64); err == nil {
					results = append(results, ParseResult{IsReport: true, Pages: int(val * 20), ReportType: "juz"})
				}
			}
			
			workMsg = workMsg[:loc[0]] + strings.Repeat(" ", loc[1]-loc[0]) + workMsg[loc[1]:]
		}
	}
	*message = workMsg
	return results
}

func (p *ReportParser) extractSurahAyah(message *string) []ParseResult {
	sep := `\s*(?:-+|s/d|sampai|sd|ke|dari)\s*`
	// Name class includes straight and curly apostrophes (U+2018/U+2019).
	// Greedy capture in the optional-number pattern keeps the full name
	// ("ali imron" instead of "ali"); a trailing "ayat" may be included and is
	// handled by the candidate search below.
	patterns := []string{
		`(?i)(?:surat|surah)\s+([a-z\s'\x{2018}\x{2019}-]+)(?:\s+(?:ayat\s+)?(\d+)(?:` + sep + `(\d+))?)?(?:[\s.,!?;:()\[\]"]|$)`,
		`(?i)\b([a-z][a-z\s'\x{2018}\x{2019}-]{2,}?)\s+ayat\s+(\d+)(?:` + sep + `(\d+))?(?:[\s.,!?;:()\[\]"]|$)`,
		`(?i)(?:baca|tilawah|membaca)\s+([a-z][a-z\s'\x{2018}\x{2019}-]{2,}?)\s+(\d+)(?:` + sep + `(\d+))?(?:[\s.,!?;:()\[\]"]|$)`,
		`(?i)\b([a-z][a-z\s'\x{2018}\x{2019}-]{2,}?)\s+(\d+)(?:` + sep + `(\d+))(?:[\s.,!?;:()\[\]"]|$)`,
		// Single ayah, e.g. "al-baqarah 255". The empty group keeps the end-ayah
		// index aligned; numbers followed by a unit are rejected below.
		`(?i)\b([a-z][a-z\s'\x{2018}\x{2019}-]{2,}?)\s+(\d+)()(?:[\s.,!?;:()\[\]"]|$)`,
		`(?i)\b([a-z][a-z\s'\x{2018}\x{2019}-]{2,})(?:[\s.,!?;:()\[\]"]|$)`,
	}
	const singleAyahPattern = 4
	// A number followed by a decimal part or a unit ("yasin 1,5 jam",
	// "al-mulk 15 menit", "an-naba 2 halaman") is not an ayah number.
	reNotAyah := regexp.MustCompile(`(?i)^(?:[.,]\d|\s*(?:halaman|hal|hlm|lembar|lbr|menit|mnt|jam|juz|kali|x|hari)\b)`)

	var results []ParseResult
	seenSurahs := make(map[string]bool)

	for idx, pattern := range patterns {
		re := regexp.MustCompile(pattern)
		matches := re.FindAllStringSubmatchIndex(*message, -1)
		for _, loc := range matches {
			if strings.TrimSpace((*message)[loc[0]:loc[1]]) == "" {
				continue
			}
			if idx == singleAyahPattern && reNotAyah.MatchString((*message)[loc[5]:]) {
				continue
			}

			fullCapturedName := strings.TrimSpace((*message)[loc[2]:loc[3]])
			words := strings.Fields(fullCapturedName)
			surahNum := findSurahInWords(words)

			if surahNum > 0 {
				officialName := GetSurahName(surahNum)
				if seenSurahs[officialName] {
					*message = (*message)[:loc[0]] + strings.Repeat(" ", loc[1]-loc[0]) + (*message)[loc[1]:]
					continue
				}

				startAyahStr := ""
				endAyahStr := ""
				if len(loc) > 4 && loc[4] != -1 { startAyahStr = (*message)[loc[4]:loc[5]] }
				if len(loc) > 6 && loc[6] != -1 { endAyahStr = (*message)[loc[6]:loc[7]] }

				var startAyah, endAyah int
				maxAyah := getSurahMaxAyahs(surahNum)
				if startAyahStr != "" {
					startAyah, _ = strconv.Atoi(startAyahStr)
					if endAyahStr != "" { endAyah, _ = strconv.Atoi(endAyahStr) } else { endAyah = startAyah }
				} else { startAyah = 1; endAyah = maxAyah }

				if startAyah < 1 { startAyah = 1 }
				if startAyah > maxAyah { startAyah = maxAyah }
				if endAyah < startAyah { endAyah = startAyah }
				if endAyah > maxAyah { endAyah = maxAyah }

				startPage := getAyahPage(surahNum, startAyah)
				endPage := getAyahPage(surahNum, endAyah)
				pages := 1
				if startPage > 0 && endPage > 0 {
					pages = endPage - startPage + 1
					if pages < 1 { pages = 1 }
				}

				results = append(results, ParseResult{
					IsReport: true, Pages: pages, SurahName: officialName,
					StartAyah: startAyah, EndAyah: endAyah, ReportType: "surah",
				})
				seenSurahs[officialName] = true
				*message = (*message)[:loc[0]] + strings.Repeat(" ", loc[1]-loc[0]) + (*message)[loc[1]:]
			}
		}
	}
	return results
}

// findSurahInWords finds the longest contiguous run of words that resolves to
// a surah number, so a captured name like "alhamdulillah ali imron ayat" still
// resolves to "ali imron" (Ali 'Imran) instead of a shorter misleading match.
func findSurahInWords(words []string) int {
	for n := len(words); n >= 1; n-- {
		for i := 0; i+n <= len(words); i++ {
			candidate := strings.Join(words[i:i+n], " ")
			if num := FindSurahNumber(candidate); num > 0 {
				return num
			}
		}
	}
	return 0
}

// FormatSurahInfo returns a formatted string like "Surat Al-Baqarah ayat 1-30 (5 halaman)"
func (r *ParseResult) FormatSurahInfo() string {
	if r.SurahName == "" {
		return ""
	}
	if r.StartAyah > 0 && r.EndAyah > 0 && r.StartAyah != r.EndAyah {
		return fmt.Sprintf("Surat %s ayat %d - %d", r.SurahName, r.StartAyah, r.EndAyah)
	}
	if r.StartAyah > 0 {
		return fmt.Sprintf("Surat %s ayat %d", r.SurahName, r.StartAyah)
	}
	return fmt.Sprintf("Surat %s (seluruh surat)", r.SurahName)
}

// getAyahPage looks up the Mushaf page for a given surah:ayah from the local dataset
func getAyahPage(surahNum, ayahNum int) int {
	if surahMap, ok := MushafPages[surahNum]; ok {
		if page, ok := surahMap[ayahNum]; ok {
			return page
		}
		// fallback: if ayahNum is out of range, try to get closest valid ayah
		maxAyah := getSurahMaxAyahs(surahNum)
		if ayahNum <= 0 {
			return surahMap[1]
		}
		if ayahNum > maxAyah {
			return surahMap[maxAyah]
		}
	}
	return 0
}

// getSurahMaxAyahs returns the total number of ayahs in a surah from the local dataset
func getSurahMaxAyahs(surahNum int) int {
	if surahMap, ok := MushafPages[surahNum]; ok {
		maxAyah := 0
		for ayah := range surahMap {
			if ayah > maxAyah {
				maxAyah = ayah
			}
		}
		return maxAyah
	}
	return 1
}

// extractDuration finds patterns like "1 jam 30 menit", "1.5 jam", "15 menit"
func (p *ReportParser) extractDuration(message *string) int {
	totalMinutes := 0

	// 1. Check for "X jam Y menit"
	reJamMenit := regexp.MustCompile(`(?i)(\d+)\s*jam\s+(\d+)\s*menit`)
	if loc := reJamMenit.FindStringSubmatchIndex(*message); loc != nil {
		jam, _ := strconv.Atoi((*message)[loc[2]:loc[3]])
		menit, _ := strconv.Atoi((*message)[loc[4]:loc[5]])
		totalMinutes += (jam * 60) + menit
		*message = (*message)[:loc[0]] + strings.Repeat(" ", loc[1]-loc[0]) + (*message)[loc[1]:]
		return totalMinutes
	}

	// 2. Check for "X.X jam" or "X,X jam"
	reJamDecimal := regexp.MustCompile(`(?i)(\d+[.,]\d+)\s*jam`)
	if loc := reJamDecimal.FindStringSubmatchIndex(*message); loc != nil {
		valStr := strings.ReplaceAll((*message)[loc[2]:loc[3]], ",", ".")
		val, _ := strconv.ParseFloat(valStr, 64)
		totalMinutes += int(val * 60)
		*message = (*message)[:loc[0]] + strings.Repeat(" ", loc[1]-loc[0]) + (*message)[loc[1]:]
		return totalMinutes
	}

	// 3. Check for "X jam"
	reJam := regexp.MustCompile(`(?i)(\d+)\s*jam`)
	if loc := reJam.FindStringSubmatchIndex(*message); loc != nil {
		jam, _ := strconv.Atoi((*message)[loc[2]:loc[3]])
		totalMinutes += jam * 60
		*message = (*message)[:loc[0]] + strings.Repeat(" ", loc[1]-loc[0]) + (*message)[loc[1]:]
	}

	// 4. Check for "X menit"
	reMenit := regexp.MustCompile(`(?i)(\d+)\s*menit`)
	if loc := reMenit.FindStringSubmatchIndex(*message); loc != nil {
		menit, _ := strconv.Atoi((*message)[loc[2]:loc[3]])
		totalMinutes += menit
		*message = (*message)[:loc[0]] + strings.Repeat(" ", loc[1]-loc[0]) + (*message)[loc[1]:]
	}

	return totalMinutes
}
