package main

import (
	"database/sql"
	"encoding/json"
	"fmt"
	"log"
	"net/http"
	"os"
	"strconv"
	"strings"
	"time"

	_ "github.com/mattn/go-sqlite3"
)

type Survey struct {
	ID          int64     `json:"id"`
	Name        string    `json:"name"`
	Description string    `json:"description"`
	Status      string    `json:"status"`
	CreatedAt   time.Time `json:"created_at"`
	Questions   []Question `json:"questions,omitempty"`
}

type Question struct {
	ID       int64    `json:"id"`
	SurveyID int64    `json:"survey_id,omitempty"`
	Type     string   `json:"type"`
	Title    string   `json:"title"`
	OrderNum int      `json:"order_num"`
	Options  []Option `json:"options,omitempty"`
}

type Option struct {
	ID         int64  `json:"id"`
	QuestionID int64  `json:"question_id,omitempty"`
	Text       string `json:"text"`
	OrderNum   int    `json:"order_num"`
}

type CreateSurveyRequest struct {
	Name        string     `json:"name"`
	Description string     `json:"description"`
	Questions   []Question `json:"questions"`
}

type SubmitRequest struct {
	EmployeeName string            `json:"employee_name"`
	Answers      map[string]string `json:"answers"`
}

type OptionStat struct {
	Text      string  `json:"text"`
	Count     int     `json:"count"`
	Percent   float64 `json:"percent"`
}

type QuestionStat struct {
	ID        int64         `json:"id"`
	Type      string        `json:"type"`
	Title     string        `json:"title"`
	Options   []OptionStat  `json:"options,omitempty"`
	TextAnswers []string    `json:"text_answers,omitempty"`
}

type SurveyStats struct {
	SurveyID      int64          `json:"survey_id"`
	SurveyName    string         `json:"survey_name"`
	TotalResponses int           `json:"total_responses"`
	Questions     []QuestionStat `json:"questions"`
}

var db *sql.DB

func main() {
	var err error
	db, err = sql.Open("sqlite3", "./survey.db")
	if err != nil {
		log.Fatal(err)
	}
	defer db.Close()

	if err := db.Ping(); err != nil {
		log.Fatal(err)
	}

	if err := initDB(); err != nil {
		log.Fatal(err)
	}

	http.HandleFunc("/", serveStatic)
	http.HandleFunc("/api/surveys", handleSurveys)
	http.HandleFunc("/api/surveys/", handleSurveyByID)

	fmt.Println("Server running on 0.0.0.0:8080")
	log.Fatal(http.ListenAndServe("0.0.0.0:8080", nil))
}

func initDB() error {
	sql := `
	CREATE TABLE IF NOT EXISTS surveys (
		id INTEGER PRIMARY KEY AUTOINCREMENT,
		name TEXT NOT NULL,
		description TEXT,
		status TEXT DEFAULT 'open',
		created_at DATETIME DEFAULT CURRENT_TIMESTAMP
	);

	CREATE TABLE IF NOT EXISTS questions (
		id INTEGER PRIMARY KEY AUTOINCREMENT,
		survey_id INTEGER NOT NULL,
		type TEXT NOT NULL,
		title TEXT NOT NULL,
		order_num INTEGER DEFAULT 0,
		FOREIGN KEY (survey_id) REFERENCES surveys(id) ON DELETE CASCADE
	);

	CREATE TABLE IF NOT EXISTS options (
		id INTEGER PRIMARY KEY AUTOINCREMENT,
		question_id INTEGER NOT NULL,
		text TEXT NOT NULL,
		order_num INTEGER DEFAULT 0,
		FOREIGN KEY (question_id) REFERENCES questions(id) ON DELETE CASCADE
	);

	CREATE TABLE IF NOT EXISTS responses (
		id INTEGER PRIMARY KEY AUTOINCREMENT,
		survey_id INTEGER NOT NULL,
		employee_name TEXT NOT NULL,
		created_at DATETIME DEFAULT CURRENT_TIMESTAMP,
		UNIQUE(survey_id, employee_name),
		FOREIGN KEY (survey_id) REFERENCES surveys(id) ON DELETE CASCADE
	);

	CREATE TABLE IF NOT EXISTS answers (
		id INTEGER PRIMARY KEY AUTOINCREMENT,
		response_id INTEGER NOT NULL,
		question_id INTEGER NOT NULL,
		answer_text TEXT NOT NULL,
		FOREIGN KEY (response_id) REFERENCES responses(id) ON DELETE CASCADE,
		FOREIGN KEY (question_id) REFERENCES questions(id) ON DELETE CASCADE
	);
	`
	_, err := db.Exec(sql)
	return err
}

func serveStatic(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodGet {
		http.Error(w, "Method not allowed", http.StatusMethodNotAllowed)
		return
	}

	path := r.URL.Path
	if path == "/" {
		path = "/index.html"
	}

	filePath := "./static" + path
	if _, err := os.Stat(filePath); os.IsNotExist(err) {
		filePath = "./static/index.html"
	}

	data, err := os.ReadFile(filePath)
	if err != nil {
		http.Error(w, "File not found", http.StatusNotFound)
		return
	}

	if strings.HasSuffix(filePath, ".html") {
		w.Header().Set("Content-Type", "text/html; charset=utf-8")
	} else if strings.HasSuffix(filePath, ".css") {
		w.Header().Set("Content-Type", "text/css; charset=utf-8")
	} else if strings.HasSuffix(filePath, ".js") {
		w.Header().Set("Content-Type", "application/javascript; charset=utf-8")
	} else if strings.HasSuffix(filePath, ".json") {
		w.Header().Set("Content-Type", "application/json; charset=utf-8")
	} else if strings.HasSuffix(filePath, ".png") {
		w.Header().Set("Content-Type", "image/png")
	} else if strings.HasSuffix(filePath, ".jpg") || strings.HasSuffix(filePath, ".jpeg") {
		w.Header().Set("Content-Type", "image/jpeg")
	} else if strings.HasSuffix(filePath, ".svg") {
		w.Header().Set("Content-Type", "image/svg+xml")
	}

	w.Write(data)
}

func handleSurveys(w http.ResponseWriter, r *http.Request) {
	switch r.Method {
	case http.MethodGet:
		listSurveys(w, r)
	case http.MethodPost:
		createSurvey(w, r)
	default:
		http.Error(w, "Method not allowed", http.StatusMethodNotAllowed)
	}
}

func handleSurveyByID(w http.ResponseWriter, r *http.Request) {
	pathParts := strings.Split(r.URL.Path, "/")
	if len(pathParts) < 4 {
		http.Error(w, "Invalid path", http.StatusBadRequest)
		return
	}

	id, err := strconv.ParseInt(pathParts[3], 10, 64)
	if err != nil {
		http.Error(w, "Invalid survey ID", http.StatusBadRequest)
		return
	}

	if len(pathParts) >= 5 {
		switch pathParts[4] {
		case "submit":
			if r.Method == http.MethodPost {
				submitResponse(w, r, id)
				return
			}
		case "stats":
			if r.Method == http.MethodGet {
				getStats(w, r, id)
				return
			}
		case "close":
			if r.Method == http.MethodPost {
				closeSurvey(w, r, id)
				return
			}
		}
		http.Error(w, "Invalid endpoint", http.StatusBadRequest)
		return
	}

	if r.Method == http.MethodGet {
		getSurvey(w, r, id)
	} else {
		http.Error(w, "Method not allowed", http.StatusMethodNotAllowed)
	}
}

func listSurveys(w http.ResponseWriter, r *http.Request) {
	rows, err := db.Query(`SELECT id, name, description, status, created_at FROM surveys ORDER BY created_at DESC`)
	if err != nil {
		http.Error(w, err.Error(), http.StatusInternalServerError)
		return
	}
	defer rows.Close()

	surveys := []Survey{}
	for rows.Next() {
		var s Survey
		err := rows.Scan(&s.ID, &s.Name, &s.Description, &s.Status, &s.CreatedAt)
		if err != nil {
			http.Error(w, err.Error(), http.StatusInternalServerError)
			return
		}
		surveys = append(surveys, s)
	}

	writeJSON(w, surveys)
}

func createSurvey(w http.ResponseWriter, r *http.Request) {
	var req CreateSurveyRequest
	if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
		http.Error(w, err.Error(), http.StatusBadRequest)
		return
	}

	if strings.TrimSpace(req.Name) == "" {
		http.Error(w, "Survey name is required", http.StatusBadRequest)
		return
	}

	tx, err := db.Begin()
	if err != nil {
		http.Error(w, err.Error(), http.StatusInternalServerError)
		return
	}
	defer tx.Rollback()

	res, err := tx.Exec(`INSERT INTO surveys (name, description) VALUES (?, ?)`, req.Name, req.Description)
	if err != nil {
		http.Error(w, err.Error(), http.StatusInternalServerError)
		return
	}

	surveyID, err := res.LastInsertId()
	if err != nil {
		http.Error(w, err.Error(), http.StatusInternalServerError)
		return
	}

	for qIdx, q := range req.Questions {
		if strings.TrimSpace(q.Title) == "" {
			http.Error(w, "Question title is required", http.StatusBadRequest)
			return
		}
		if q.Type != "radio" && q.Type != "checkbox" && q.Type != "text" {
			http.Error(w, "Invalid question type", http.StatusBadRequest)
			return
		}

		qRes, err := tx.Exec(`INSERT INTO questions (survey_id, type, title, order_num) VALUES (?, ?, ?, ?)`,
			surveyID, q.Type, q.Title, qIdx)
		if err != nil {
			http.Error(w, err.Error(), http.StatusInternalServerError)
			return
		}

		questionID, err := qRes.LastInsertId()
		if err != nil {
			http.Error(w, err.Error(), http.StatusInternalServerError)
			return
		}

		if q.Type == "radio" || q.Type == "checkbox" {
			for oIdx, opt := range q.Options {
				if strings.TrimSpace(opt.Text) == "" {
					http.Error(w, "Option text is required", http.StatusBadRequest)
					return
				}
				_, err := tx.Exec(`INSERT INTO options (question_id, text, order_num) VALUES (?, ?, ?)`,
					questionID, opt.Text, oIdx)
				if err != nil {
					http.Error(w, err.Error(), http.StatusInternalServerError)
					return
				}
			}
		}
	}

	if err := tx.Commit(); err != nil {
		http.Error(w, err.Error(), http.StatusInternalServerError)
		return
	}

	writeJSON(w, map[string]int64{"id": surveyID})
}

func getSurvey(w http.ResponseWriter, r *http.Request, id int64) {
	var s Survey
	err := db.QueryRow(`SELECT id, name, description, status, created_at FROM surveys WHERE id = ?`, id).
		Scan(&s.ID, &s.Name, &s.Description, &s.Status, &s.CreatedAt)
	if err != nil {
		if err == sql.ErrNoRows {
			http.Error(w, "Survey not found", http.StatusNotFound)
		} else {
			http.Error(w, err.Error(), http.StatusInternalServerError)
		}
		return
	}

	qRows, err := db.Query(`SELECT id, type, title, order_num FROM questions WHERE survey_id = ? ORDER BY order_num`, id)
	if err != nil {
		http.Error(w, err.Error(), http.StatusInternalServerError)
		return
	}
	var questions []Question
	for qRows.Next() {
		var q Question
		err := qRows.Scan(&q.ID, &q.Type, &q.Title, &q.OrderNum)
		if err != nil {
			qRows.Close()
			http.Error(w, err.Error(), http.StatusInternalServerError)
			return
		}
		questions = append(questions, q)
	}
	qRows.Close()

	for i := range questions {
		q := &questions[i]
		if q.Type == "radio" || q.Type == "checkbox" {
			oRows, err := db.Query(`SELECT id, text, order_num FROM options WHERE question_id = ? ORDER BY order_num`, q.ID)
			if err != nil {
				http.Error(w, err.Error(), http.StatusInternalServerError)
				return
			}
			var options []Option
			for oRows.Next() {
				var o Option
				err := oRows.Scan(&o.ID, &o.Text, &o.OrderNum)
				if err != nil {
					oRows.Close()
					http.Error(w, err.Error(), http.StatusInternalServerError)
					return
				}
				options = append(options, o)
			}
			oRows.Close()
			q.Options = options
		}
	}
	s.Questions = questions

	writeJSON(w, s)
}

func submitResponse(w http.ResponseWriter, r *http.Request, surveyID int64) {
	var s Survey
	err := db.QueryRow(`SELECT id, status FROM surveys WHERE id = ?`, surveyID).
		Scan(&s.ID, &s.Status)
	if err != nil {
		if err == sql.ErrNoRows {
			http.Error(w, "Survey not found", http.StatusNotFound)
		} else {
			http.Error(w, err.Error(), http.StatusInternalServerError)
		}
		return
	}

	if s.Status == "closed" {
		http.Error(w, "Survey is closed", http.StatusBadRequest)
		return
	}

	var req SubmitRequest
	if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
		http.Error(w, err.Error(), http.StatusBadRequest)
		return
	}

	employeeName := strings.TrimSpace(req.EmployeeName)
	if employeeName == "" {
		http.Error(w, "Employee name is required", http.StatusBadRequest)
		return
	}

	var exists int
	err = db.QueryRow(`SELECT COUNT(*) FROM responses WHERE survey_id = ? AND employee_name = ?`,
		surveyID, employeeName).Scan(&exists)
	if err != nil {
		http.Error(w, err.Error(), http.StatusInternalServerError)
		return
	}
	if exists > 0 {
		http.Error(w, "You have already submitted this survey", http.StatusBadRequest)
		return
	}

	qRows, err := db.Query(`SELECT id, type FROM questions WHERE survey_id = ?`, surveyID)
	if err != nil {
		http.Error(w, err.Error(), http.StatusInternalServerError)
		return
	}
	defer qRows.Close()

	validQuestions := make(map[int64]string)
	for qRows.Next() {
		var qID int64
		var qType string
		if err := qRows.Scan(&qID, &qType); err != nil {
			http.Error(w, err.Error(), http.StatusInternalServerError)
			return
		}
		validQuestions[qID] = qType
	}

	tx, err := db.Begin()
	if err != nil {
		http.Error(w, err.Error(), http.StatusInternalServerError)
		return
	}
	defer tx.Rollback()

	res, err := tx.Exec(`INSERT INTO responses (survey_id, employee_name) VALUES (?, ?)`,
		surveyID, employeeName)
	if err != nil {
		http.Error(w, err.Error(), http.StatusInternalServerError)
		return
	}

	responseID, err := res.LastInsertId()
	if err != nil {
		http.Error(w, err.Error(), http.StatusInternalServerError)
		return
	}

	for qIDStr, answer := range req.Answers {
		qID, err := strconv.ParseInt(qIDStr, 10, 64)
		if err != nil {
			continue
		}
		if _, ok := validQuestions[qID]; !ok {
			continue
		}

		_, err = tx.Exec(`INSERT INTO answers (response_id, question_id, answer_text) VALUES (?, ?, ?)`,
			responseID, qID, answer)
		if err != nil {
			http.Error(w, err.Error(), http.StatusInternalServerError)
			return
		}
	}

	if err := tx.Commit(); err != nil {
		http.Error(w, err.Error(), http.StatusInternalServerError)
		return
	}

	writeJSON(w, map[string]string{"status": "success"})
}

func getStats(w http.ResponseWriter, r *http.Request, surveyID int64) {
	var s Survey
	err := db.QueryRow(`SELECT id, name FROM surveys WHERE id = ?`, surveyID).
		Scan(&s.ID, &s.Name)
	if err != nil {
		if err == sql.ErrNoRows {
			http.Error(w, "Survey not found", http.StatusNotFound)
		} else {
			http.Error(w, err.Error(), http.StatusInternalServerError)
		}
		return
	}

	var totalResponses int
	err = db.QueryRow(`SELECT COUNT(*) FROM responses WHERE survey_id = ?`, surveyID).Scan(&totalResponses)
	if err != nil {
		http.Error(w, err.Error(), http.StatusInternalServerError)
		return
	}

	qRows, err := db.Query(`SELECT id, type, title FROM questions WHERE survey_id = ? ORDER BY order_num`, surveyID)
	if err != nil {
		http.Error(w, err.Error(), http.StatusInternalServerError)
		return
	}
	var questions []QuestionStat
	for qRows.Next() {
		var qs QuestionStat
		err := qRows.Scan(&qs.ID, &qs.Type, &qs.Title)
		if err != nil {
			qRows.Close()
			http.Error(w, err.Error(), http.StatusInternalServerError)
			return
		}
		questions = append(questions, qs)
	}
	qRows.Close()

	for i := range questions {
		qs := &questions[i]
		if qs.Type == "radio" || qs.Type == "checkbox" {
			oRows, err := db.Query(`SELECT id, text FROM options WHERE question_id = ? ORDER BY order_num`, qs.ID)
			if err != nil {
				http.Error(w, err.Error(), http.StatusInternalServerError)
				return
			}
			var opts []struct {
				ID   int64
				Text string
			}
			for oRows.Next() {
				var opt struct {
					ID   int64
					Text string
				}
				if err := oRows.Scan(&opt.ID, &opt.Text); err != nil {
					oRows.Close()
					http.Error(w, err.Error(), http.StatusInternalServerError)
					return
				}
				opts = append(opts, opt)
			}
			oRows.Close()

			var options []OptionStat
			for _, opt := range opts {
				var count int
				if qs.Type == "radio" {
					err = db.QueryRow(`SELECT COUNT(*) FROM answers WHERE question_id = ? AND answer_text = ?`,
						qs.ID, strconv.FormatInt(opt.ID, 10)).Scan(&count)
				} else {
					optIDStr := strconv.FormatInt(opt.ID, 10)
					err = db.QueryRow(`SELECT COUNT(*) FROM answers WHERE question_id = ? AND (answer_text = ? OR answer_text LIKE ? OR answer_text LIKE ? OR answer_text LIKE ?)`,
						qs.ID, optIDStr,
						optIDStr+",%",
						"%,"+optIDStr,
						"%,"+optIDStr+",%").Scan(&count)
				}
				if err != nil {
					http.Error(w, err.Error(), http.StatusInternalServerError)
					return
				}

				percent := 0.0
				if totalResponses > 0 {
					percent = float64(count) / float64(totalResponses) * 100
				}

				options = append(options, OptionStat{
					Text:    opt.Text,
					Count:   count,
					Percent: percent,
				})
			}
			qs.Options = options
		} else if qs.Type == "text" {
			aRows, err := db.Query(`SELECT answer_text FROM answers WHERE question_id = ?`, qs.ID)
			if err != nil {
				http.Error(w, err.Error(), http.StatusInternalServerError)
				return
			}
			var textAnswers []string
			for aRows.Next() {
				var txt string
				if err := aRows.Scan(&txt); err != nil {
					aRows.Close()
					http.Error(w, err.Error(), http.StatusInternalServerError)
					return
				}
				textAnswers = append(textAnswers, txt)
			}
			aRows.Close()
			qs.TextAnswers = textAnswers
		}
	}

	stats := SurveyStats{
		SurveyID:       s.ID,
		SurveyName:     s.Name,
		TotalResponses: totalResponses,
		Questions:      questions,
	}

	writeJSON(w, stats)
}

func closeSurvey(w http.ResponseWriter, r *http.Request, surveyID int64) {
	_, err := db.Exec(`UPDATE surveys SET status = 'closed' WHERE id = ?`, surveyID)
	if err != nil {
		http.Error(w, err.Error(), http.StatusInternalServerError)
		return
	}
	writeJSON(w, map[string]string{"status": "success"})
}

func writeJSON(w http.ResponseWriter, v interface{}) {
	w.Header().Set("Content-Type", "application/json")
	json.NewEncoder(w).Encode(v)
}
