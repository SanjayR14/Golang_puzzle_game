package main

import (
	"context"
	"fmt"
	"log"
	"net/http"
	"os"
	"strings"
	"time"

	"github.com/joho/godotenv"
	"go.mongodb.org/mongo-driver/bson"          
	"go.mongodb.org/mongo-driver/mongo"         
	"go.mongodb.org/mongo-driver/mongo/options" 
	"golang.org/x/crypto/bcrypt"               
	// "go.mongodb.org/mongo-driver/bson/primitive" 
)
var (
	mongoURI        string         
	dbName          = "userAuthDB" 
	collectionName  = "users"    
	client          *mongo.Client
	usersCollection *mongo.Collection
)
type User struct {
	Name         string `bson:"name"`
	Email        string `bson:"email"`
	PasswordHash string `bson:"passwordHash"`
}

func initMongoDB() error {
	mongoURI = os.Getenv("MONGODB_URI")
	if mongoURI == "" {
		log.Fatal("FATAL: MONGODB_URI environment variable not set.")
	}

	ctx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
	defer cancel()

	var err error
	clientOptions := options.Client().ApplyURI(mongoURI)
	client, err = mongo.Connect(ctx, clientOptions)
	if err != nil {
		return fmt.Errorf("failed to connect to MongoDB: %w", err)
	}
	err = client.Ping(ctx, nil)
	if err != nil {
		return fmt.Errorf("failed to ping MongoDB: %w", err)
	}

	log.Println("Successfully connected to MongoDB!")
	usersCollection = client.Database(dbName).Collection(collectionName)

	return nil
}

func hashPassword(password string) (string, error) {
	bytes, err := bcrypt.GenerateFromPassword([]byte(password), bcrypt.DefaultCost) // Use default cost (currently 10)
	return string(bytes), err
}

func checkPasswordHash(password, hash string) bool {
	err := bcrypt.CompareHashAndPassword([]byte(hash), []byte(password))
	return err == nil // Returns true if password matches hash
}

// --- HTTP Handlers ---

// Serves the static HTML files
func serveStaticFile(fileName string) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		log.Printf("Serving file: %s for request path: %s", fileName, r.URL.Path)
		http.ServeFile(w, r, fileName)
	}
}

// Handles the signup form submission
func handleSignup(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodPost {
		http.Error(w, "Only POST method is allowed", http.StatusMethodNotAllowed)
		return
	}

	// 1. Parse Form Data
	if err := r.ParseForm(); err != nil {
		http.Error(w, "Failed to parse form data", http.StatusBadRequest)
		log.Printf("Error parsing signup form: %v", err)
		return
	}

	name := r.FormValue("name")
	email := r.FormValue("email")
	password := r.FormValue("password")
	confirmPassword := r.FormValue("confirm_password") // Ensure name matches HTML form
	fmt.Println("Form Values:", name, email, password, confirmPassword)
	// 2. Basic Validation
	if name == "" || email == "" || password == "" || confirmPassword == "" {
		http.Error(w, "All fields are required", http.StatusBadRequest)
		return
	}

	if !strings.HasSuffix(email, "@gmail.com") {
		http.Error(w, "Email must be a valid @gmail.com address", http.StatusBadRequest)
		return
	}

	if password != confirmPassword {
		http.Error(w, "Passwords do not match", http.StatusBadRequest)
		return
	}

	if len(password) < 8 { // Add basic password length check
		http.Error(w, "Password must be at least 8 characters long", http.StatusBadRequest)
		return
	}

	// 3. Check if Email (Username) Already Exists
	ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
	defer cancel()

	var existingUser User
	err := usersCollection.FindOne(ctx, bson.M{"email": email}).Decode(&existingUser)

	if err == nil {
		// User found - email already exists
		http.Error(w, "Email address already registered", http.StatusConflict) // 409 Conflict is appropriate
		return
	} else if err != mongo.ErrNoDocuments {
		// A different database error occurred
		http.Error(w, "Database error checking email", http.StatusInternalServerError)
		log.Printf("Error checking email existence: %v", err)
		return
	}
	// If err is mongo.ErrNoDocuments, it means the email is unique, proceed.

	// 4. Hash the Password
	hashedPassword, err := hashPassword(password)
	if err != nil {
		http.Error(w, "Failed to process password", http.StatusInternalServerError)
		log.Printf("Error hashing password: %v", err)
		return
	}

	// 5. Create New User Document
	newUser := User{
		Name:         name,
		Email:        email,
		PasswordHash: hashedPassword,
	}

	// 6. Insert User into MongoDB
	ctxInsert, cancelInsert := context.WithTimeout(context.Background(), 5*time.Second)
	defer cancelInsert()

	_, err = usersCollection.InsertOne(ctxInsert, newUser)
	if err != nil {
		http.Error(w, "Failed to create account", http.StatusInternalServerError)
		log.Printf("Error inserting new user: %v", err)
		return
	}

	log.Printf("Successfully registered user: %s", email)

	// 7. Redirect to Index Page on Success
	// IMPORTANT: For production, use sessions/JWTs instead of immediate redirect.
	// This simple redirect implies index.html doesn't require authentication itself.
	http.Redirect(w, r, "http://localhost:9080/static/index.html", http.StatusSeeOther) // 303 See Other is standard after POST
}

// Handles the login form submission
func handleLogin(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodPost {
		http.Error(w, "Only POST method is allowed", http.StatusMethodNotAllowed)
		return
	}

	// 1. Parse Form Data
	if err := r.ParseForm(); err != nil {
		http.Error(w, "Failed to parse form data", http.StatusBadRequest)
		log.Printf("Error parsing login form: %v", err)
		return
	}

	// Use 'email' from the form as the username for login
	email := r.FormValue("username") // Assuming login form has name="username" for the email field
	password := r.FormValue("password")
	fmt.Println("Login Form Values:", email, password)
	// 2. Basic Validation
	if email == "" || password == "" {
		http.Error(w, "Email (Username) and Password are required", http.StatusBadRequest)
		return
	}

	// 3. Find User by Email (Username)
	ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
	defer cancel()

	var foundUser User
	err := usersCollection.FindOne(ctx, bson.M{"email": email}).Decode(&foundUser)

	if err != nil {
		if err == mongo.ErrNoDocuments {
			// User not found - Do NOT specify whether email or password was wrong for security
			http.Error(w, "Invalid email or password", http.StatusUnauthorized) // 401 Unauthorized
			log.Printf("Login failed (user not found): %s", email)
		} else {
			// Other database error
			http.Error(w, "Database error during login", http.StatusInternalServerError)
			log.Printf("Error finding user during login: %v", err)
		}
		return
	}

	// 4. Compare Passwords
	if !checkPasswordHash(password, foundUser.PasswordHash) {
		// Password doesn't match
		http.Error(w, "Invalid email or password", http.StatusUnauthorized) // 401 Unauthorized
		log.Printf("Login failed (password mismatch): %s", email)
		return
	}

	// 5. Login Successful - Redirect to Index Page
	log.Printf("Successfully logged in user: %s", email)

	// IMPORTANT: Real applications need session management (cookies, JWT) here
	// to keep the user logged in on subsequent requests to protected pages like index.html.
	// This simple redirect works only if index.html is not protected.
	http.Redirect(w, r, "http://localhost:9080/static/index.html", http.StatusSeeOther) // 303 See Other
}

// --- Main Function ---
func main() {
	// Initialize MongoDB Connection
	err := godotenv.Load() // <--- ADD THIS LINE
	if err != nil {
		// Don't make it fatal, maybe the vars are set externally
		log.Println("Warning: Could not load .env file:", err)
	}
	// --- End loading .env file ---

	// Initialize MongoDB Connection (Now it can read the loaded MONGODB_URI)
	err = initMongoDB()
	if err != nil {
		log.Fatalf("FATAL: Failed to initialize MongoDB: %v", err)
	}

	// Ensure client disconnects when application exits
	defer func() {
		if err = client.Disconnect(context.TODO()); err != nil {
			log.Printf("Error disconnecting from MongoDB: %v", err)
		} else {
			log.Println("Disconnected from MongoDB.")
		}
	}()

	// --- HTTP Routing ---
	// Serve static HTML files
	http.HandleFunc("/login", serveStaticFile("login.html"))   // Serve login page on GET /login
	http.HandleFunc("/signup", serveStaticFile("signup.html")) // Serve signup page on GET /signup
	// Serve index.html (needed for the redirect target, could be protected in real app)
	http.HandleFunc("/index.html", serveStaticFile("index.html"))

	// Serve CSS file(s) - Crucial for styling!
	http.HandleFunc("/style.css", serveStaticFile("style.css"))

	// Handle form submissions
	http.HandleFunc("/api/signup", handleSignup) // Endpoint for signup POST request
	http.HandleFunc("/api/login", handleLogin)   // Endpoint for login POST request

	// Redirect root path to login page
	http.HandleFunc("/", func(w http.ResponseWriter, r *http.Request) {
		// Prevent infinite redirect if someone requests "/" explicitly after login
		if r.URL.Path != "/" {
			http.NotFound(w, r)
			return
		}
		http.Redirect(w, r, "/login", http.StatusFound) // 302 Found for temporary redirect
	})

	// --- Start Server ---
	port := "6050" // You can make this configurable
	log.Printf("Server starting on http://localhost:%s", port)
	err = http.ListenAndServe(":"+port, nil)
	if err != nil {
		log.Fatalf("FATAL: Server failed to start: %v", err)
	}
}
