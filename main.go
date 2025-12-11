package main

import (
	"crypto/rand"
	"database/sql"
	"encoding/hex"
	"fmt"
	"html/template"
	"log"
	"net/http"
	"strconv"

	_ "github.com/lib/pq"
)

var db *sql.DB

func main() {
	var err error
	connStr := "user=shashwot password=1234 dbname=billsplitter sslmode=disable"
	db, err = sql.Open("postgres", connStr)
	if err != nil {
		log.Fatal("Database connection failed:", err)
	}
	defer db.Close()

	if err := db.Ping(); err != nil {
		log.Fatal("Database ping failed:", err)
	}
	log.Println("✓ Database connected")

	server := http.Server{
		Addr: "127.0.0.1:8080",
	}

	http.HandleFunc("/signup", signup)
	http.HandleFunc("/submit", signupForm)
	http.HandleFunc("/login", login)
	http.HandleFunc("/dashboard", dashboard)
	http.HandleFunc("/logout", logout)
	http.HandleFunc("/bills/create", createBillPage)
	http.HandleFunc("/bills/created", myBills)
	http.HandleFunc("/bills/owing", billsIOweMoney)
	http.HandleFunc("/bills/", billDetail) 

	log.Println("✓ Server started at:  http://127.0.0.1:8080")
	server.ListenAndServe()
}

// SIGNUP

func signup(w http.ResponseWriter, r *http.Request) {
	tmpl, err := template.ParseFiles("templates/signup.html")
	if err != nil {
		log. Println(err)
		http.Error(w, err.Error(), http.StatusInternalServerError)
		return
	}
	tmpl.Execute(w, nil)
}

func signupForm(w http.ResponseWriter, r *http.Request) {
	if err := r.ParseForm(); err != nil {
		http.Error(w, err.Error(), http.StatusBadRequest)
		return
	}

	username := r.Form.Get("username")
	password := r.Form.Get("password")

	_, err := db.Exec(`INSERT INTO users (username, password) VALUES ($1, $2)`, username, password)

	if err != nil {
		http.Error(w, "Username already taken", http.StatusBadRequest)
		return
	}

	http.Redirect(w, r, "/login", http.StatusSeeOther)
}

// LOGIN

func login(w http.ResponseWriter, r *http.Request) {
	if r.Method == "GET" {
		tmpl, err := template.ParseFiles("templates/login.html")
		if err != nil {
			http.Error(w, err.Error(), http.StatusInternalServerError)
			return
		}
		tmpl.Execute(w, nil)
		return
	}

	r.ParseForm()
	username := r.Form.Get("username")
	password := r.Form.Get("password")

	var userID int
	var storedPassword string

	err := db.QueryRow(`SELECT id, password FROM users WHERE username=$1`, username).Scan(&userID, &storedPassword)

	if err != nil {
		http.Error(w, "User not found", http.StatusUnauthorized)
		return
	}
	if storedPassword != password {
		http.Error(w, "Incorrect password", http.StatusUnauthorized)
		return
	}

	token := generateToken()

	_, err = db.Exec(`INSERT INTO sessions (token, user_id) VALUES ($1, $2)`, token, userID)
	if err != nil {
		http.Error(w, "Failed to create session", http.StatusInternalServerError)
		return
	}

	http.SetCookie(w, &http.Cookie{
		Name:     "session_token",
		Value:    token,
		Path:     "/",
		HttpOnly: true,
	})

	http.Redirect(w, r, "/dashboard", http.StatusSeeOther)
}


// DASHBOARD

func dashboard(w http.ResponseWriter, r *http.Request) {
	cookie, err := r.Cookie("session_token")
	log.Println(cookie)
	if err != nil {
		http.Redirect(w, r, "/login", http.StatusSeeOther)
		return
	}

	var userID int
	var username string
	err = db. QueryRow(`
		SELECT u.id, u.username 
		FROM sessions s 
		JOIN users u ON s.user_id=u.id 
		WHERE s.token=$1
	`, cookie.Value).Scan(&userID, &username)

	if err != nil {
		http.Redirect(w, r, "/login", http.StatusSeeOther)
		return
	}

	var billsCreated int
	db.QueryRow(`SELECT COUNT(*) FROM bills WHERE creator_id = $1`, userID).Scan(&billsCreated)

	var billsOwing int
	db.QueryRow(`SELECT COUNT(*) FROM participants WHERE user_id = $1`, userID).Scan(&billsOwing)

	data := struct {
		Username     string
		BillsCreated int
		BillsOwing   int
	}{
		Username:     username,
		BillsCreated: billsCreated,
		BillsOwing:   billsOwing,
	}
	
	log.Println(data)

	tmpl, err := template.ParseFiles("templates/dashboard.html")
	if err != nil {
		http.Error(w, err.Error(), http.StatusInternalServerError)
		return
	}
	tmpl.Execute(w, data)
}

// LOGOUT

func logout(w http.ResponseWriter, r *http.Request) {
	cookie, err := r.Cookie("session_token")
	if err == nil {
		db. Exec(`DELETE FROM sessions WHERE token = $1`, cookie.Value)
	}

	http.SetCookie(w, &http.Cookie{
		Name:   "session_token",
		Value:  "",
		Path:   "/",
		MaxAge: -1,
	})

	http.Redirect(w, r, "/login", http.StatusSeeOther)
}


// HELPER

func generateToken() string {
	b := make([]byte, 16)
	rand.Read(b)
	return hex.EncodeToString(b)
}

func getUserID(r *http.Request) (int, error) {
	cookie, err := r.Cookie("session_token")
	if err != nil {
		return 0, err
	}

	var userID int
	err = db.QueryRow(`SELECT user_id FROM sessions WHERE token = $1`, cookie.Value).Scan(&userID)
	return userID, err
}

// CREATE BILL

func createBillPage(w http.ResponseWriter, r *http.Request) {
	userID, err := getUserID(r)
	if err != nil {
		http.Redirect(w, r, "/login", http.StatusSeeOther)
		return
	}

	if r.Method == "GET" {
		tmpl, err := template.ParseFiles("templates/create_bill.html")
		if err != nil {
			http.Error(w, "Template error:  "+err.Error(), http.StatusInternalServerError)
			return
		}
		tmpl. Execute(w, nil)
		return
	}

	r.ParseForm()
	description := r.Form.Get("description")
	log.Println(description)


	var billID int
	err = db.QueryRow(`
		INSERT INTO bills (creator_id, description) 
		VALUES ($1, $2) 
		RETURNING id
	`, userID, description).Scan(&billID)

	if err != nil {
		http.Error(w, "Failed to create bill", http.StatusInternalServerError)
		return
	}

	http.Redirect(w, r, fmt.Sprintf("/bills/%d", billID), http.StatusSeeOther)
}


// MY BILLS (Bills I Created)

func myBills(w http.ResponseWriter, r *http.Request) {
	userID, err := getUserID(r)
	if err != nil {
		http.Redirect(w, r, "/login", http.StatusSeeOther)
		return
	}

	rows, err := db.Query(`
		SELECT id, description, status, created_at 
		FROM bills 
		WHERE creator_id = $1 
		ORDER BY created_at DESC
	`, userID)
	if err != nil {
		http.Error(w, err.Error(), http.StatusInternalServerError)
		return
	}
	defer rows.Close()

	type Bill struct {
		ID          int
		Description string
		Status      string
		CreatedAt   string
	}

	var bills []Bill
	for rows.Next() {
		var b Bill
		rows.Scan(&b.ID, &b.Description, &b.Status, &b.CreatedAt)
		bills = append(bills, b)
	}

	data := struct {
		Bills []Bill
	}{
		Bills: bills,
	}

	tmpl, err := template. ParseFiles("templates/my_bills.html")
	if err != nil {
		http.Error(w, "Template error: "+err.Error(), http.StatusInternalServerError)
		return
	}
	tmpl.Execute(w, data)
}


// BILLS I OWE MONEY ON

func billsIOweMoney(w http.ResponseWriter, r *http.Request) {
	userID, err := getUserID(r)
	if err != nil {
		http.Redirect(w, r, "/login", http.StatusSeeOther)
		return
	}

	rows, err := db.Query(`
		SELECT b.id, b.description, p.amount_owed, p.is_paid, b.status, u.username
		FROM participants p
		JOIN bills b ON p.bill_id = b.id
		JOIN users u ON b.creator_id = u.id
		WHERE p.user_id = $1
		ORDER BY b.created_at DESC
	`, userID)
	if err != nil {
		http.Error(w, err.Error(), http.StatusInternalServerError)
		return
	}
	defer rows.Close()

	type Bill struct {
		ID int
		Description string
		AmountOwed int64
		AmountOwedNPR string
		IsPaid bool
		Status string
		CreatorName string
	}

	var bills []Bill
	for rows.Next() {
		var b Bill
		rows.Scan(&b.ID, &b. Description, &b.AmountOwed, &b.IsPaid, &b.Status, &b.CreatorName)
		b.AmountOwedNPR = fmt.Sprintf("%.2f", float64(b.AmountOwed)/100.0)
		bills = append(bills, b)
	}

	data := struct {
		Bills []Bill
	}{
		Bills: bills,
	}

	tmpl, err := template.ParseFiles("templates/bills_owing.html")
	if err != nil {
		http.Error(w, "Template error: "+err.Error(), http.StatusInternalServerError)
		return
	}
	tmpl.Execute(w, data)
}

// BILL DETAIL


func billDetail(w http.ResponseWriter, r *http.Request) {
	log.Println("DEBUG billDetail: Full URL:", r.URL.Path)
	
	userID, err := getUserID(r)
	if err != nil {
		http.Redirect(w, r, "/login", http.StatusSeeOther)
		return
	}

	// Extract the path after /bills/
	path := r.URL.Path[len("/bills/"):]
	log.Println("path: ", path)
	
	// Check for sub-routes and delegate
	if len(path) > 0 {
		// Try to extract bill ID and action
		parts := splitPath(path)
		log.Println("parts: ", parts)
		
		if len(parts) >= 2 {
			// parts[0] = bill ID, parts[1+] = action
			if parts[1] == "participants" && len(parts) == 3 && parts[2] == "add" {
				addParticipant(w, r, parts[0])
				return
			}
			if parts[1] == "debts" && len(parts) == 3 && parts[2] == "add" {
				addDebtItem(w, r, parts[0])
				return
			}
			if parts[1] == "finalize" {
				finalizeBill(w, r, parts[0])
				return
			}
			if parts[1] == "pay" {
				markPaid(w, r, parts[0])
				return
			}
		}
	}

	billID, err := strconv.Atoi(path)
	if err != nil {
		http.Error(w, "Invalid bill ID", http.StatusBadRequest)
		return
	}

	type Bill struct {
		ID          int
		Description string
		Status      string
		CreatorID   int
		CreatorName string
	}
	var bill Bill
	err = db.QueryRow(`
		SELECT b.id, b.description, b.status, b.creator_id, u.username
		FROM bills b
		JOIN users u ON b.creator_id = u.id
		WHERE b.id = $1
	`, billID).Scan(&bill.ID, &bill.Description, &bill.Status, &bill.CreatorID, &bill.CreatorName)

	if err != nil {
		http.Error(w, "Bill not found", http.StatusNotFound)
		return
	}

	rows, _ := db.Query(`
		SELECT p.id, u.username, p.amount_owed, p.is_paid
		FROM participants p
		JOIN users u ON p.user_id = u.id
		WHERE p.bill_id = $1
	`, billID)
	defer rows.Close()

	type Participant struct {
		ID            int
		Username      string
		AmountOwed    int64
		// AmountOwedNPR string
		IsPaid        bool
	}

	var participants []Participant
	for rows.Next() {
		var p Participant
		rows.Scan(&p.ID, &p.Username, &p.AmountOwed, &p.IsPaid)
		// p.AmountOwedNPR = fmt.Sprintf("%.2f", float64(p.AmountOwed)/100.0)
		// log.Println("p.AmountOwedNPR:", p.AmountOwedNPR)
		participants = append(participants, p)
	}

	data := struct {
		Bill         Bill
		Participants []Participant
		IsCreator    bool
	}{
		Bill:         bill,
		Participants: participants,
		IsCreator:    bill.CreatorID == userID,
	}

	tmpl, err := template.ParseFiles("templates/bill_detail.html")
	if err != nil {
		http.Error(w, "Template error:  "+err.Error(), http.StatusInternalServerError)
		return
	}
	tmpl.Execute(w, data)
}

// Helper function to split URL path
func splitPath(path string) []string {
	var parts []string
	current := ""
	for _, ch := range path {
		if ch == '/' {
			if current != "" {
				parts = append(parts, current)
				current = ""
			}
		} else {
			current += string(ch)
		}
	}
	if current != "" {
		parts = append(parts, current)
	}
	return parts
}

// ADD PARTICIPANT

func addParticipant(w http.ResponseWriter, r *http.Request, billIDStr string) {
	log.Println("DEBUG addParticipant: Bill ID string:", billIDStr)
	
	billID, err := strconv. Atoi(billIDStr)
	if err != nil {
		http.Error(w, "Invalid bill ID:  "+billIDStr, http.StatusBadRequest)
		return
	}

	r.ParseForm()
	username := r.Form.Get("username")
	
	log.Println("DEBUG addParticipant: Adding user", username, "to bill", billID)

	// Find user by username
	var participantUserID int
	err = db.QueryRow(`SELECT id FROM users WHERE username = $1`, username).Scan(&participantUserID)
	if err != nil {
		http.Error(w, "User '"+username+"' not found", http.StatusNotFound)
		return
	}

	// Add participant
	_, err = db.Exec(`INSERT INTO participants (bill_id, user_id) VALUES ($1, $2)`, billID, participantUserID)
	if err != nil {
		http.Error(w, "Failed to add participant: "+err.Error(), http.StatusBadRequest)
		return
	}

	log.Println("DEBUG addParticipant: Success!")
	http.Redirect(w, r, fmt.Sprintf("/bills/%d", billID), http.StatusSeeOther)
}

// ADD DEBT ITEM

func addDebtItem(w http.ResponseWriter, r *http.Request, billIDStr string) {
	billID, _ := strconv.Atoi(billIDStr)
	
	r.ParseForm()
	participantIDStr := r.Form.Get("participant_id")
	itemName := r.Form.Get("item_name")
	amountStr := r.Form.Get("amount")

	participantID, _ := strconv.Atoi(participantIDStr)
	amount, _ := strconv.ParseInt(amountStr, 10, 64)
	// amountPaisa := int64(amountNPR * 100)

	_, err := db.Exec(`
		INSERT INTO debt_items (participant_id, item_name, price)
		VALUES ($1, $2, $3)
	`, participantID, sql.NullString{String: itemName, Valid: itemName != ""}, amount)

	if err != nil {
		http.Error(w, err.Error(), http.StatusInternalServerError)
		return
	}

	_, err = db.Exec(`UPDATE participants SET amount_owed = amount_owed + $1 WHERE id = $2`,
	amount, participantID)

	if err != nil {
		http.Error(w, err.Error(), http.StatusInternalServerError)
		return
	}

	http.Redirect(w, r, fmt. Sprintf("/bills/%d", billID), http.StatusSeeOther)
}

// FINALIZE BILL

func finalizeBill(w http.ResponseWriter, r *http.Request, billIDStr string) {
	billID, _ := strconv.Atoi(billIDStr)

	rows, _ := db.Query(`
		SELECT participant_id, SUM(price)
		FROM debt_items
		WHERE participant_id IN (SELECT id FROM participants WHERE bill_id = $1)
		GROUP BY participant_id
	`, billID)
	defer rows.Close()

	for rows.Next() {
		var participantID int
		var total int64
		rows.Scan(&participantID, &total)
		db.Exec(`UPDATE participants SET amount_owed = $1 WHERE id = $2`, total, participantID)
	}

	db.Exec(`UPDATE bills SET status = 'finalized', finalized_at = NOW() WHERE id = $1`, billID)

	http.Redirect(w, r, fmt. Sprintf("/bills/%d", billID), http.StatusSeeOther)
}

// MARK PAID

func markPaid(w http.ResponseWriter, r *http.Request, billIDStr string) {
	userID, err := getUserID(r)
	if err != nil {
		http.Redirect(w, r, "/login", http.StatusSeeOther)
		return
	}

	billID, _ := strconv.Atoi(billIDStr)

	_, err = db.Exec(`
		UPDATE participants 
		SET is_paid = true 
		WHERE bill_id = $1 AND user_id = $2
	`, billID, userID)

	if err != nil {
		http.Error(w, err.Error(), http.StatusBadRequest)
		return
	}

	http.Redirect(w, r, fmt.Sprintf("/bills/%d", billID), http.StatusSeeOther)
}
