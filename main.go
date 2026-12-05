package main

import (
	"database/sql"
	"encoding/json"
	"errors"
	"fmt"
	"log"
	"net/http"
	"os"
	"sort"
	"strings"
	"sync/atomic"
	"time"

	"github.com/encode7419/chirpy/internal/auth"
	"github.com/encode7419/chirpy/internal/database"
	"github.com/google/uuid"
	"github.com/joho/godotenv"
	_ "github.com/lib/pq"
)

type apiConfig struct {
	fileserverHits atomic.Int32
	db             *database.Queries
	platform       string
	jwtsecret      string
	polkakey       string
}

func (cfg *apiConfig) middlewareMetricsInc(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		cfg.fileserverHits.Add(1)
		next.ServeHTTP(w, r)
	})
}

type User struct {
	ID          uuid.UUID `json:"id"`
	CreatedAt   time.Time `json:"created_at"`
	UpdatedAt   time.Time `json:"updated_at"`
	Email       string    `json:"email"`
	IsChirpyRed bool      `json:"is_chirpy_red"`
}

type Chirp struct {
	ID        uuid.UUID `json:"id"`
	CreatedAt time.Time `json:"created_at"`
	UpdatedAt time.Time `json:"updated_at"`
	Body      string    `json:"body"`
	UserId    uuid.UUID `json:"user_id"`
}

func (cfg *apiConfig) userReg(w http.ResponseWriter, req *http.Request) {
	type emailStr struct {
		Email    string `json:"email"`
		Password string `json:"password"`
	}
	decoder := json.NewDecoder(req.Body)
	params := emailStr{}
	err := decoder.Decode(&params)
	if err != nil {
		log.Printf("Error decoding parameters: %s", err)
		respondWithError(w, 400, "Couldn't decode parameters")
		return
	}
	password, err := auth.HashPassword(params.Password)
	if err != nil {
		log.Printf("Couldn't hash password: %s", err)
		respondWithError(w, 500, "Couldn't hash password")
		return
	}

	UserParams := database.CreateUserParams{
		Email:          params.Email,
		HashedPassword: password,
	}
	user, err := cfg.db.CreateUser(req.Context(), UserParams)
	if err != nil {
		log.Printf("Couldn't create user %s", err)
		respondWithError(w, 500, "Couldn't create user")
		return
	}
	copiedUser := User{
		ID:          user.ID,
		CreatedAt:   user.CreatedAt,
		UpdatedAt:   user.UpdatedAt,
		Email:       user.Email,
		IsChirpyRed: user.IsChirpyRed,
	}
	respondWithJSON(w, 201, copiedUser)
}
func (cfg *apiConfig) apiCounter(w http.ResponseWriter, req *http.Request) {
	msg := "<html>\n  <body>\n    <h1>Welcome, Chirpy Admin</h1>\n    <p>Chirpy has been visited %d times!</p>\n  </body>\n</html>"
	fmt.Fprintf(w, msg, cfg.fileserverHits.Load())
}

func (cfg *apiConfig) resetCounter(w http.ResponseWriter, req *http.Request) {
	if cfg.platform != "dev" {
		respondWithError(w, 403, "Forbidden")
		return
	}
	err := cfg.db.DeleteUsers(req.Context())
	if err != nil {
		respondWithError(w, 500, "User deletion failed")
		return
	}
	cfg.fileserverHits.Store(0)
}
func (cfg *apiConfig) loginValidation(w http.ResponseWriter, req *http.Request) {
	type parameters struct {
		Email    string `json:"email"`
		Password string `json:"password"`
	}
	decoder := json.NewDecoder(req.Body)
	params := parameters{}
	err := decoder.Decode(&params)
	if err != nil {
		log.Printf("Error decoding parameters: %s", err)
		respondWithError(w, 400, "Couldn't decode parameters")
		return
	}
	user, err := cfg.db.SearchUserEmail(req.Context(), params.Email)
	if err != nil {
		log.Printf("Incorrect email or password.")
		respondWithError(w, 401, "Incorrect email or password.")
		return
	}

	pw, err := auth.CheckPasswordHash(params.Password, user.HashedPassword)
	if err != nil || !pw {
		log.Printf("Incorrect email or password.")
		respondWithError(w, 401, "Incorrect email or password.")
		return
	}
	durationTime := time.Hour

	token, err := auth.MakeJWT(user.ID, cfg.jwtsecret, durationTime)
	if err != nil {
		respondWithError(w, 500, "Couldn't create token")
		return
	}
	refreshToken := auth.MakeRefreshToken()
	refreshTokenTTL := time.Hour * 1440
	_, err = cfg.db.CreateRefreshToken(req.Context(), database.CreateRefreshTokenParams{
		Token:     refreshToken,
		UserID:    user.ID,
		ExpiresAt: time.Now().Add(refreshTokenTTL),
	})
	if err != nil {
		respondWithError(w, 500, "Couldn't create token")
		return
	}
	type loginUser struct {
		User
		Token        string `json:"token"`
		RefreshToken string `json:"refresh_token"`
	}
	validUser := loginUser{
		User: User{
			ID:          user.ID,
			CreatedAt:   user.CreatedAt,
			UpdatedAt:   user.UpdatedAt,
			Email:       user.Email,
			IsChirpyRed: user.IsChirpyRed},
		Token:        token,
		RefreshToken: refreshToken,
	}

	respondWithJSON(w, 200, validUser)

}

func respondWithJSON(w http.ResponseWriter, code int, payload interface{}) {
	response, err := json.Marshal(payload)
	if err != nil {
		log.Printf("Error marshaling JSON: %s", err)
		w.WriteHeader(500)
		return
	}
	w.Header().Set("Content-Type", "application/json")
	w.WriteHeader(code)
	w.Write(response)
}
func respondWithError(w http.ResponseWriter, code int, msg string) {
	type returnErr struct {
		Error string `json:"error"`
	}
	respBody := returnErr{
		Error: msg,
	}
	respondWithJSON(w, code, respBody)
}

func chirpProfanityFilter(msg string) string {
	profanities := map[string]string{
		"kerfuffle": "****",
		"sharbert":  "****",
		"fornax":    "****",
	}
	splitMsgs := strings.Split(msg, " ")

	for x, m := range splitMsgs {
		if _, ok := profanities[strings.ToLower(m)]; ok {
			splitMsgs[x] = "****"
		}
	}
	joinedMsgs := strings.Join(splitMsgs, " ")
	return joinedMsgs

}
func (cfg *apiConfig) refreshToken(w http.ResponseWriter, req *http.Request) {
	bearerToken, err := auth.GetBearerToken(req.Header)
	if err != nil {
		log.Printf("Missing bearer token")
		respondWithError(w, 401, "401 Unauthorized")
		return
	}
	userID, err := cfg.db.GetUserFromRefreshToken(req.Context(), bearerToken)
	if err != nil {
		log.Printf("Invalid token")
		respondWithError(w, 401, "401 Unauthorized")
		return
	}
	durationTime := time.Hour
	jwtToken, err := auth.MakeJWT(userID, cfg.jwtsecret, durationTime)
	if err != nil {
		respondWithError(w, 500, "Couldn't create token")
		return
	}
	type Token struct {
		Token string `json:"token"`
	}
	newToken := Token{
		Token: jwtToken,
	}
	respondWithJSON(w, 200, newToken)
}
func (cfg *apiConfig) revokeToken(w http.ResponseWriter, req *http.Request) {
	bearerToken, err := auth.GetBearerToken(req.Header)
	if err != nil {
		log.Printf("Missing bearer token")
		respondWithError(w, 401, "401 Unauthorized")
		return
	}
	err = cfg.db.RevokeRefreshToken(req.Context(), bearerToken)
	if err != nil {
		respondWithError(w, 500, "Couldn't revoke token")
		return
	}
	w.WriteHeader(204)
}
func (cfg *apiConfig) changeInfo(w http.ResponseWriter, req *http.Request) {
	type parameters struct {
		Email    string `json:"email"`
		Password string `json:"password"`
	}
	bearerToken, err := auth.GetBearerToken(req.Header)
	if err != nil {
		log.Printf("Missing bearer token")
		respondWithError(w, 401, "401 Unauthorized")
		return
	}
	userID, err := auth.ValidateJWT(bearerToken, cfg.jwtsecret)
	if err != nil {
		respondWithError(w, 401, "401 Unauthorized")
		return
	}
	decoder := json.NewDecoder(req.Body)
	params := parameters{}
	err = decoder.Decode(&params)
	if err != nil {
		log.Printf("Error decoding parameters: %s", err)
		respondWithError(w, 400, "Error decoding parameters")
		return
	}
	hashedPassword, err := auth.HashPassword(params.Password)
	if err != nil {
		log.Printf("Couldn't hash password: %s", err)
		respondWithError(w, 500, "Couldn't hash password")
		return
	}
	updatedInfo, err := cfg.db.UpdateUserInfo(req.Context(), database.UpdateUserInfoParams{HashedPassword: hashedPassword,
		Email: params.Email, ID: userID})
	if err != nil {
		log.Printf("Couldn't update user info: %s", err)
		respondWithError(w, 500, "Couldn't update user info")
		return
	}
	userInfo := User{
		ID:          updatedInfo.ID,
		CreatedAt:   updatedInfo.CreatedAt,
		UpdatedAt:   updatedInfo.UpdatedAt,
		Email:       updatedInfo.Email,
		IsChirpyRed: updatedInfo.IsChirpyRed,
	}
	respondWithJSON(w, 200, userInfo)
}
func (cfg *apiConfig) deleteChirp(w http.ResponseWriter, req *http.Request) {
	bearerToken, err := auth.GetBearerToken(req.Header)
	if err != nil {
		log.Printf("Missing bearer token")
		respondWithError(w, 401, "401 Unauthorized")
		return
	}
	userID, err := auth.ValidateJWT(bearerToken, cfg.jwtsecret)
	if err != nil {
		respondWithError(w, 401, "401 Unauthorized")
		return
	}
	chirpIDString := req.PathValue("chirpID")
	chirpID, err := uuid.Parse(chirpIDString)
	if err != nil {
		log.Printf("Couldn't parse chirp ID %s", err)
		respondWithError(w, 400, "Couldn't parse chirp ID")
		return
	}
	chirp, err := cfg.db.GetOneChirp(req.Context(), chirpID)
	if err != nil {
		log.Printf("Couldn't retrieve chirp %s", err)
		respondWithError(w, 404, "Couldn't retrieve chirp")
		return
	}
	if userID != chirp.UserID {
		respondWithError(w, 403, "Forbidden")
		return
	}
	_, err = cfg.db.DeleteOneChirp(req.Context(), chirpID)
	if err != nil {
		respondWithError(w, 500, "Couldn't delete chirp")
		return
	}
	w.WriteHeader(204)

}
func (cfg *apiConfig) upgradeUser(w http.ResponseWriter, req *http.Request) {
	api, err := auth.GetAPIKey(req.Header)
	if err != nil {
		log.Printf("Missing api key")
		respondWithError(w, 401, "401 Unauthorized")
		return
	}
	if api != cfg.polkakey {
		w.WriteHeader(401)
		return
	}
	type parameters struct {
		Event string `json:"event"`
		Data  struct {
			UserID uuid.UUID `json:"user_id"`
		} `json:"data"`
	}
	decoder := json.NewDecoder(req.Body)
	params := parameters{}
	err = decoder.Decode(&params)
	if err != nil {
		log.Printf("Error decoding parameters: %s", err)
		w.WriteHeader(400)
		return
	}
	if params.Event != "user.upgraded" {
		w.WriteHeader(204)
		return
	}
	_, err = cfg.db.UpgradeChirpyUser(req.Context(), params.Data.UserID)
	if err != nil {
		if errors.Is(err, sql.ErrNoRows) {
			respondWithError(w, 404, "No user found")
			return
		}
		log.Printf("DB error")
		respondWithError(w, 500, "Server error")
		return
	}

	w.WriteHeader(204)
}
func (cfg *apiConfig) createChirp(w http.ResponseWriter, req *http.Request) {
	type parameters struct {
		Body   string    `json:"body"`
		UserId uuid.UUID `json:"user_id"`
	}
	bearerToken, err := auth.GetBearerToken(req.Header)
	if err != nil {
		log.Printf("Missing bearer token")
		respondWithError(w, 401, "401 Unauthorized")
		return
	}
	userID, err := auth.ValidateJWT(bearerToken, cfg.jwtsecret)
	if err != nil {
		respondWithError(w, 401, "401 Unauthorized")
		return
	}

	decoder := json.NewDecoder(req.Body)
	params := parameters{}
	err = decoder.Decode(&params)
	if err != nil {
		log.Printf("Error decoding parameters: %s", err)
		w.WriteHeader(400)
		return
	}
	if len(params.Body) > 140 {
		respondWithError(w, 400, "Chirp is too long")
		return
	}

	cleanedStr := chirpProfanityFilter(params.Body)
	chirp, err := cfg.db.CreateChirp(req.Context(), database.CreateChirpParams{Body: cleanedStr, UserID: userID})
	if err != nil {
		log.Printf("Couldn't create chirp %s", err)
		respondWithError(w, 500, "Couldn't create chirp")
		return
	}
	createdChirp := Chirp{
		ID:        chirp.ID,
		CreatedAt: chirp.CreatedAt,
		UpdatedAt: chirp.UpdatedAt,
		Body:      chirp.Body,
		UserId:    userID,
	}
	respondWithJSON(w, 201, createdChirp)
}
func (cfg *apiConfig) GetAllChirps(w http.ResponseWriter, req *http.Request) {
	orderBy := req.URL.Query().Get("sort")
	authorID := req.URL.Query().Get("author_id")
	var dbChirps []database.Chirp
	var err error
	if authorID != "" {
		userID, err := uuid.Parse(authorID)
		if err != nil {
			log.Printf("Couldn't parse user id %s", err)
			respondWithError(w, 400, "Couldn't parse user id")
			return
		}
		dbChirps, err = cfg.db.GetAllChirpsFromUser(req.Context(), userID)
		if err != nil {
			log.Printf("Couldn't retrieve chirps by user id")
			respondWithError(w, 500, "Couldn't retrieve chirps by user id")
			return
		}
	} else {
		dbChirps, err = cfg.db.GetAllChirps(req.Context())
		if err != nil {
			log.Printf("Couldnt retrieve chirps %s", err)
			respondWithError(w, 500, "Couldn't retrieve chirps")
			return
		}
	}
	chirps := make([]Chirp, 0, len(dbChirps))
	for _, c := range dbChirps {
		chirps = append(chirps, Chirp{
			ID:        c.ID,
			CreatedAt: c.CreatedAt,
			UpdatedAt: c.UpdatedAt,
			Body:      c.Body,
			UserId:    c.UserID,
		})
	}
	if orderBy != "desc" {
		sort.Slice(chirps, func(i, j int) bool {
			return chirps[i].CreatedAt.Before(chirps[j].CreatedAt)
		})
	} else {
		sort.Slice(chirps, func(i, j int) bool {
			return chirps[i].CreatedAt.After(chirps[j].CreatedAt)
		})

	}
	respondWithJSON(w, 200, chirps)
}
func (cfg *apiConfig) getOneChirp(w http.ResponseWriter, req *http.Request) {
	chirpIDString := req.PathValue("chirpID")
	chirpID, err := uuid.Parse(chirpIDString)
	if err != nil {
		log.Printf("Couldn't parse chirp ID %s", err)
		respondWithError(w, 400, "Couldn't parse chirp ID")
		return
	}
	oneChirp, err := cfg.db.GetOneChirp(req.Context(), chirpID)
	if err != nil {
		log.Printf("Couldn't retrieve chirp %s", err)
		respondWithError(w, 404, "Couldn't retrieve chirp")
		return
	}
	oneChirpJson := Chirp{
		ID:        oneChirp.ID,
		CreatedAt: oneChirp.CreatedAt,
		UpdatedAt: oneChirp.UpdatedAt,
		Body:      oneChirp.Body,
		UserId:    oneChirp.UserID,
	}
	respondWithJSON(w, 200, oneChirpJson)
}

func main() {
	godotenv.Load()
	dbURL := os.Getenv("DB_URL")
	platform := os.Getenv("PLATFORM")
	JWTSECRET := os.Getenv("JWT_SECRET")
	polkaKey := os.Getenv("POLKA_KEY")
	if dbURL == "" {
		log.Fatal("DB_URL must be set")
	}
	dbConn, err := sql.Open("postgres", dbURL)
	if err != nil {
		log.Fatalf("Error opening database: %s", err)
	}
	dbQueries := database.New(dbConn)

	apiCfg := apiConfig{
		fileserverHits: atomic.Int32{},
		db:             dbQueries,
		platform:       platform,
		jwtsecret:      JWTSECRET,
		polkakey:       polkaKey,
	}
	appHandler := http.StripPrefix("/app", http.FileServer(http.Dir("./public/")))
	mux := http.NewServeMux()
	mux.Handle("/app/", apiCfg.middlewareMetricsInc(appHandler))
	mux.Handle("/assets/", http.StripPrefix("/assets/", http.FileServer(http.Dir("./public/assets"))))
	mux.HandleFunc("GET /api/healthz", func(w http.ResponseWriter, req *http.Request) {
		w.Header().Set("Content-Type", "text/plain; charset=utf-8")
		w.WriteHeader(http.StatusOK)
		w.Write([]byte("OK"))
	})
	mux.HandleFunc("GET /admin/metrics", apiCfg.apiCounter)
	mux.HandleFunc("POST /admin/reset", apiCfg.resetCounter)
	mux.HandleFunc("POST /api/chirps", apiCfg.createChirp)
	mux.HandleFunc("POST /api/users", apiCfg.userReg)
	mux.HandleFunc("GET /api/chirps", apiCfg.GetAllChirps)
	mux.HandleFunc("GET /api/chirps/{chirpID}", apiCfg.getOneChirp)
	mux.HandleFunc("POST /api/login", apiCfg.loginValidation)
	mux.HandleFunc("POST /api/refresh", apiCfg.refreshToken)
	mux.HandleFunc("POST /api/revoke", apiCfg.revokeToken)
	mux.HandleFunc("PUT /api/users", apiCfg.changeInfo)
	mux.HandleFunc("DELETE /api/chirps/{chirpID}", apiCfg.deleteChirp)
	mux.HandleFunc("POST /api/polka/webhooks", apiCfg.upgradeUser)
	server := &http.Server{Addr: ":8080", Handler: mux}
	server.ListenAndServe()

}
