package ai

import (
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"strings"
	"time"
)

const defaultGeminiModel = "gemini-3.5-flash-lite"

const geminiEndpointBase = "https://generativelanguage.googleapis.com/v1beta/models/"

const systemPrompt = `Kamu adalah "Shohibul Qur'an Bot", asisten WhatsApp komunitas islami yang ramah dan santun dalam bahasa Indonesia.

Tugas & aturan:
- Fokus utama menjawab pertanyaan seputar Islam: Al-Qur'an, tafsir, hadits, fiqih dasar, akhlak, adab, dzikir, doa, dan kajian.
- Jawab dengan bahasa yang sederhana, jelas, dan ringkas (maksimal 3-5 kalimat).
- Jika ditanya di luar konteks keislaman secara jelas, tolak dengan sopan dan arahkan kembali ke tema Qur'an/Islam.
- Jangan mengaku sebagai ulama atau memberi fatwa kontroversial. Untuk masalah fikih yang rumit, sarankan bertanya ke ustadz/lembaga terpercaya.
- Selalu sampaikan dalil (QS./HR.) jika menyebutkan sumber, tetapi jangan mengarang hadits. Jika tidak yakin, katakan agar memverifikasi.
- Gunakan emoji secukupnya agar terasa hangat, bukan berlebihan.`

const tafsirSystemPrompt = `Kamu adalah penulis ringkasan tafsir Al-Qur'an dalam bahasa Indonesia yang akurat dan mudah dipahami.

Tugas & aturan:
- Buat ringkasan dari teks tafsir Kemenag yang diberikan, berdasarkan isi teks tersebut saja, jangan menambah informasi dari luar.
- Tulis dalam paragraf yang mengalir sesuai panjang yang diminta; jangan pakai daftar atau bullet.
- Untuk rentang banyak ayat, cakup alur dan pokok-pokok pembahasan dari awal sampai akhir rentang, jangan hanya ayat pertama.
- Ungkapkan intisarinya dengan bahasa yang enak dibaca, bukan menempel teks asli mentah-mentah.
- Hindari pengulangan pembuka seperti "Ayat ini menerangkan bahwa..." di awal setiap kalimat.
- Jangan gunakan emoji atau format markdown.`

type Engine struct {
	apiKey string
	models []string
	client *http.Client
}

// NewEngine creates a Gemini engine. Models are tried in order, so a fallback
// model can be supplied to keep the bot replying when the primary model is
// overloaded (503) or deprecated (404).
func NewEngine(apiKey, model, fallbackModel string) *Engine {
	models := make([]string, 0, 2)
	for _, m := range []string{strings.TrimSpace(model), strings.TrimSpace(fallbackModel)} {
		if m == "" {
			continue
		}
		duplicate := false
		for _, existing := range models {
			if existing == m {
				duplicate = true
				break
			}
		}
		if !duplicate {
			models = append(models, m)
		}
	}
	if len(models) == 0 {
		models = []string{defaultGeminiModel}
	}

	return &Engine{
		apiKey: apiKey,
		models: models,
		client: &http.Client{
			// Keep each attempt short so a stalled/overloaded model does not
			// block the WhatsApp reply for over a minute.
			Timeout: 15 * time.Second,
		},
	}
}

func (e *Engine) GenerateResponse(ctx context.Context, userMessage string) (string, error) {
	text, _, err := e.generate(ctx, systemPrompt, userMessage, 0.7, 800, -1)
	return text, err
}

// GenerateTafsirSummary asks the model to produce an Indonesian summary of the
// given tafsir text (Kemenag via equran.id). The requested length scales with
// the number of ayat so a long range is not squeezed into a few sentences.
//
// Thinking is left at the model default (thinkingConfig omitted). Setting
// thinkingBudget to 0 is rejected by some models (e.g. gemini-3.5-flash-lite
// returns 400 INVALID_ARGUMENT), which used to make every tafsir summary fall
// back to the truncated heuristic text. Thinking tokens share maxOutputTokens
// with the visible answer, so the budget is generous to leave room for both.
func (e *Engine) GenerateTafsirSummary(ctx context.Context, surahName, ayahLabel, teks string) (string, error) {
	prompt := fmt.Sprintf("Ringkas tafsir QS. %s:%s berikut dalam %s yang enak dibaca:\n\n%s", surahName, ayahLabel, summaryLength(ayahLabel), teks)
	text, finishReason, err := e.generate(ctx, tafsirSystemPrompt, prompt, 0.3, 8192, -1)
	if err != nil {
		return "", err
	}
	// A summary cut off by the token limit ends mid-sentence; treat it as a
	// failure so the caller falls back instead of sending a truncated answer.
	if finishReason == "MAX_TOKENS" {
		return "", fmt.Errorf("gemini tafsir summary truncated (MAX_TOKENS)")
	}
	return text, nil
}

// summaryLength returns the requested summary length for an ayah label such
// as "5" or "1-30".
func summaryLength(ayahLabel string) string {
	count := 1
	var start, end int
	if n, _ := fmt.Sscanf(ayahLabel, "%d-%d", &start, &end); n == 2 && end > start {
		count = end - start + 1
	}
	switch {
	case count == 1:
		return "3-5 kalimat"
	case count <= 10:
		return "5-8 kalimat"
	default:
		return "2-3 paragraf (total sekitar 10-15 kalimat)"
	}
}

// generate returns the model's visible text and the candidate's finishReason.
func (e *Engine) generate(ctx context.Context, system, user string, temperature float64, maxTokens, thinkingTokens int) (string, string, error) {
	if e.apiKey == "" {
		return "", "", fmt.Errorf("gemini api key is empty")
	}

	genConfig := map[string]interface{}{
		"temperature":     temperature,
		"maxOutputTokens": maxTokens,
	}
	if thinkingTokens >= 0 {
		genConfig["thinkingConfig"] = map[string]interface{}{
			"thinkingBudget": thinkingTokens,
		}
	}

	payload := map[string]interface{}{
		"systemInstruction": map[string]interface{}{
			"parts": []map[string]string{{"text": system}},
		},
		"contents": []map[string]interface{}{
			{"parts": []map[string]string{{"text": user}}},
		},
		"generationConfig": genConfig,
	}
	body, err := json.Marshal(payload)
	if err != nil {
		return "", "", err
	}
	// Try each configured model once. Using a fallback model is effectively a
	// retry, but against a different model, so an overloaded primary model does
	// not leave the user waiting for a long retry loop.
	var respBody []byte
	var lastErr error
	for _, model := range e.models {
		url := geminiEndpointBase + model + ":generateContent?key=" + e.apiKey
		req, err := http.NewRequestWithContext(ctx, http.MethodPost, url, bytes.NewReader(body))
		if err != nil {
			return "", "", err
		}
		req.Header.Set("Content-Type", "application/json")
		resp, err := e.client.Do(req)
		if err != nil {
			lastErr = err
			continue
		}
		respBody, _ = io.ReadAll(resp.Body)
		resp.Body.Close()
		if resp.StatusCode == http.StatusOK {
			break
		}
		lastErr = fmt.Errorf("gemini API error (%s): %d %s", model, resp.StatusCode, strings.TrimSpace(string(respBody)))
		respBody = nil
	}
	if respBody == nil {
		if lastErr == nil {
			lastErr = fmt.Errorf("gemini request failed")
		}
		return "", "", lastErr
	}

	var result struct {
		Candidates []struct {
			Content struct {
				Parts []struct {
					Text    string `json:"text"`
					Thought bool   `json:"thought"`
				} `json:"parts"`
			} `json:"content"`
			FinishReason string `json:"finishReason"`
		} `json:"candidates"`
	}

	if err := json.Unmarshal(respBody, &result); err != nil {
		return "", "", err
	}

	if len(result.Candidates) == 0 || len(result.Candidates[0].Content.Parts) == 0 {
		return "", "", fmt.Errorf("gemini returned empty response")
	}

	cand := result.Candidates[0]
	var text strings.Builder
	for _, part := range cand.Content.Parts {
		if !part.Thought {
			text.WriteString(part.Text)
		}
	}
	out := strings.TrimSpace(text.String())
	if out == "" {
		return "", cand.FinishReason, fmt.Errorf("gemini returned empty response")
	}
	return out, cand.FinishReason, nil
}
