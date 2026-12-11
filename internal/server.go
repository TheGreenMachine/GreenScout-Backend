package internal

// Centralized location to handle all server, http, and API endpoint related things

import (
	"encoding/base64"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"os"
	"path/filepath"
	"slices"
	"strconv"
	"strings"
	"time"
)

var secureCookies = false

func SetSecureCookies(value bool) {
	secureCookies = value
}

// Runs the infinite server loop with a looptime of 5 seconds.
func RunServerLoop() {
	ticker := time.NewTicker(5 * time.Second)
	quit := make(chan struct{})
	func() {
		for {
			select {
			case <-ticker.C:
				// go iterativeServerCall()
			case <-quit:
				ticker.Stop()
				return
			}
		}
	}()
}

// The call to read and parse one file in InputtedJson
func iterativeServerCall() {
	allJson, readErr := os.ReadDir(JsonInDirectory)
	if readErr != nil {
		LogErrorf(readErr, "Problem reading file %v", JsonInDirectory)
		return
	}

	// Avoid nil files
	if len(allJson) > 0 {
		// Only deal with first file
		file := allJson[0]

		// Parse and write to spreadsheet
		if len(strings.Split(file.Name(), "_")) == 2 { // Pit Scouting // TODO: Change how we seperate the JSON yeah? Also change JSON file name format too. -Leon
			pit, hadErrs := ParsePitScout(file.Name())

			if !hadErrs {
				if WritePitDataToLine(pit, GetPitRow(pit.TeamNumber)) {
					MoveFile(filepath.Join(JsonInDirectory, file.Name()), filepath.Join(JsonPitWrittenDirectory, file.Name()))
					LogMessagef("Successfully Processed %v ", file.Name())
					ModifyUserScore(pit.Scouter, Increase, 1)
				} else { // Handle any errors writing
					MoveFile(filepath.Join(JsonInDirectory, file.Name()), filepath.Join(JsonErroredDirectory, file.Name()))
					LogMessagef("Errors in writing %v to sheet, moved to %v", filepath.Join(JsonInDirectory, file.Name()), filepath.Join(JsonErroredDirectory, file.Name()))
				}
			} else { // Handle any errors opening
				MoveFile(filepath.Join(JsonInDirectory, file.Name()), filepath.Join(JsonErroredDirectory, file.Name()))
				LogMessagef("Errors in processing %v, moved to %v", filepath.Join(JsonInDirectory, file.Name()), filepath.Join(JsonErroredDirectory, file.Name()))
			}
		} else {
			team, hadErrs := Parse(file.Name(), false)

			var successfullyWrote bool

			if !hadErrs {
				if allMatching := GetAllMatching(file.Name()); CachedConfigs.UsingMultiScouting && len(allMatching) > 0 { // Multi-scouting
					var entries []TeamData
					entries = append(entries, team)
					for _, foundFile := range allMatching {
						if team.Rescouting { // If rescouting, discard other ones
							if !MoveFile(filepath.Join(JsonWrittenDirectory, foundFile), filepath.Join(JsonDiscardedDirectory, foundFile)) {
								LogMessage("File " + filepath.Join(JsonWrittenDirectory, foundFile) + " unable to be moved to Discarded")
							}
						} else {
							// Parse and add to parsed data
							parsedData, foundErrs := Parse(foundFile, true)
							if !foundErrs {
								entries = append(entries, parsedData)
							} else {
								if !MoveFile(filepath.Join(JsonWrittenDirectory, foundFile), filepath.Join(JsonErroredDirectory, foundFile)) {
									FatalLogMessage("File " + filepath.Join(JsonWrittenDirectory, foundFile) + " unable to be moved to Errored, investigate this!")
								}
							}
						}
					}

					if team.Rescouting {
						successfullyWrote = WriteTeamDataToLine(team, GetRow(team))
					} else {
						successfullyWrote = WriteMultiScoutedTeamDataToLine(
							CompileMultiMatch(entries...),
							GetRow(team),
							entries,
						)
					}
				} else { // Single scouting
					successfullyWrote = WriteTeamDataToLine(team, 2) //sheetWriter.go's append will make sure this won't override another bit of data
					//successfullyWrote = WriteTeamDataToLine(team, GetRow(team))
				}

				//Currently, there is no handling if one can't move. It will loop infinitley. This could be something to improve.
				if successfullyWrote {
					MoveFile(filepath.Join(JsonInDirectory, file.Name()), filepath.Join(JsonWrittenDirectory, file.Name()))
					LogMessagef("Successfully Processed %v ", file.Name())
					ModifyUserScore(team.Scouter, Increase, 1)
				} else {
					MoveFile(filepath.Join(JsonInDirectory, file.Name()), filepath.Join(JsonErroredDirectory, file.Name()))
					LogMessagef("Errors in writing %v to sheet, moved to %v", filepath.Join(JsonInDirectory, file.Name()), filepath.Join(JsonErroredDirectory, file.Name()))
				}
			} else {
				MoveFile(filepath.Join(JsonInDirectory, file.Name()), filepath.Join(JsonErroredDirectory, file.Name()))
				LogMessagef("Errors in processing %v, moved to %v", filepath.Join(JsonInDirectory, file.Name()), filepath.Join(JsonErroredDirectory, file.Name()))
			}

		}
	}
}

// Returns a configured server object
func SetupServer() *http.Server {
	//No authentication
	http.HandleFunc("/", handleWithCORS(handleRoot, true))
	http.HandleFunc("/pub", handleWithCORS(servePublicKey, false))
	http.HandleFunc("/schedule", handleWithCORS(handleScheduleRequest, true))
	http.HandleFunc("/leaderboard", handleWithCORS(serveLeaderboard, true))
	http.HandleFunc("/scouterLookup", handleWithCORS(serveMatchScouter, true))
	http.HandleFunc("/userInfo", handleWithCORS(serveUserInfo, true))
	http.HandleFunc("/certificateValid", handleWithCORS(handleCertificateVerification, true))
	http.HandleFunc("/getPfp", handleWithCORS(handlePfpRequest, true))
	http.HandleFunc("/generalInfo", handleWithCORS(handleGeneralInfoRequest, true))
	http.HandleFunc("/allEvents", handleWithCORS(handleEventsRequest, true))
	http.HandleFunc("/allThemes", handleWithCORS(handleThemesRequest, false))
	http.HandleFunc("/gallery", handleWithCORS(handleGalleryRequest, true))

	//Provides Authentication
	http.HandleFunc("/login", handleWithCORS(handleLoginRequest, false))
	http.HandleFunc("/logout", handleWithCORS(handleLogoutRequest, false))

	//Any Authentication
	http.HandleFunc("/dataEntry", handleWithCORS(postTeamData, true))
	http.HandleFunc("/pitScout", handleWithCORS(postPitScout, true))
	http.HandleFunc("/singleSchedule", handleWithCORS(serveScouterSchedule, true))
	http.HandleFunc("/getTheme", handleWithCORS(serveTheme, false))

	//Admin or curr user
	http.HandleFunc("/setDisplayName", handleWithCORS(setDisplayName, true))
	http.HandleFunc("/setUserPfp", handleWithCORS(setPfp, true))
	http.HandleFunc("/provideAdditions", handleWithCORS(handleFrontendAdditions, true))
	http.HandleFunc("/setColor", handleWithCORS(handleColorChange, true))
	http.HandleFunc("/setTheme", handleWithCORS(setTheme, true))
	http.HandleFunc("/currTheme", handleWithCORS(getTheme, false))

	//Admin or verified
	http.HandleFunc("/spreadsheet", handleWithCORS(serveSpreadsheet, true))

	//Admin tools
	http.HandleFunc("/addSchedule", handleWithCORS(addIndividualSchedule, true))
	http.HandleFunc("/modScore", handleWithCORS(handleScoreChange, true))
	http.HandleFunc("/allUsers", handleWithCORS(serveUsersRequest, true))
	http.HandleFunc("/addBadge", handleWithCORS(addBadge, true))
	http.HandleFunc("/badgeConfig", handleWithCORS(setBadges, false))
	http.HandleFunc("/keyChange", handleWithCORS(handleKeyChange, false))
	http.HandleFunc("/sheetChange", handleWithCORS(handleSheetChange, false))
	http.HandleFunc("/adminUserInfo", handleWithCORS(serveUserInfoForAdmins, true))

	jsrv := &http.Server{ //TODO: love of god add an https thing -Leon
		// Addr: ":8443",
		// ReadTimeout:  20 * time.Second,
		// WriteTimeout: 20 * time.Second,
	}

	if CachedConfigs.LogConfigs.Logging && CachedConfigs.LogConfigs.LoggingHttp {
		jsrv.ErrorLog = GetLogger()
	}

	return jsrv
}

// Handles calls to any non-specified extension of the domain
func handleRoot(writer http.ResponseWriter, request *http.Request) {
	httpResponsef(writer, "Problem writing http response to root request", "howdy!")
}

// Handles posting of scouting JSON to the server
func postTeamData(writer http.ResponseWriter, request *http.Request) {
	auth := getAuthFromCookies(request) // Don't care about specific role for post, everyone that is auth'd can.
	if !auth.Authed {
		writer.WriteHeader(500)
		httpResponsef(writer, "Problem writing http response to JSON post request with insufficient authentication", "Not authenticated :(")
		return
	}

	requestBytes, readErr := io.ReadAll(request.Body)
	if readErr != nil {
		LogErrorf(readErr, "Problem reading %v", request.Body)
	}

	var team TeamData
	unmarshalErr := json.Unmarshal(requestBytes, &team)
	team.Scouter = auth.Username // We shouldnt trust the client to send us the correct username

	if unmarshalErr != nil { // Handle mangling
		LogErrorf(unmarshalErr, "MANGLED: %v", requestBytes)

		newFileName := filepath.Join(JsonMangledDirectory, time.Now().String()+".json")
		mangledFile, openErr := OpenWithPermissions(newFileName)
		if openErr != nil {
			LogErrorf(openErr, "Problem creating %v", newFileName)
		}

		defer mangledFile.Close()

		writer.WriteHeader(500)

		httpResponsef(writer, "Problem writing http response to Mangled JSON", ":(")
	} else { // Handle successful unmarshalling
		//EVENT_MATCH_{COLOR}{DSNUM}_SystemTimeMS
		//TODO: file naming stuff here -Leon
		fileName := fmt.Sprintf(
			"%s_%v_%s_%v",
			GetCurrentEvent(),
			team.Match.Number,
			GetDSString(team.DriverStation.IsBlue, uint(team.DriverStation.Number)),
			time.Now().UnixMilli(),
		)

		file, openErr := OpenWithPermissions(filepath.Join(JsonInDirectory, fileName+".json"))
		if openErr != nil {
			LogErrorf(openErr, "Problem creating %v", filepath.Join(JsonInDirectory, fileName+".json"))
		}
		defer file.Close()

		encodeErr := json.NewEncoder(file).Encode(&team)
		if encodeErr != nil {
			LogErrorf(encodeErr, "Problem encoding %v", team)
		}

		httpResponsef(writer, "Problem writing http response to JSON post request", "Processed %v\n", fileName)
	}
}

// Handles posting of pit scouting JSON to the server
func postPitScout(writer http.ResponseWriter, request *http.Request) {
	auth := getAuthFromCookies(request) //Don't care about specific role for post, everyone that is auth'd can.

	if auth.Authed {
		requestBytes, readErr := io.ReadAll(request.Body)

		if readErr != nil {
			LogErrorf(readErr, "Problem reading %v", request.Body)
		}

		var pit PitScoutingData
		unmarshalErr := json.Unmarshal(requestBytes, &pit)

		if unmarshalErr != nil { // Handling mangling
			LogErrorf(unmarshalErr, "MANGLED: %v", requestBytes)

			newFileName := filepath.Join(JsonMangledDirectory, time.Now().String()+".json")
			mangledFile, openErr := OpenWithPermissions(newFileName)
			if openErr != nil {
				LogErrorf(openErr, "Problem creating %v", newFileName)
			}

			defer mangledFile.Close()

			writer.WriteHeader(500)

			httpResponsef(writer, "Problem writing http response to Mangled JSON", ":(")
		} else {
			//EVENT_TEAM.json
			fileName := fmt.Sprintf(
				"%s_%v",
				GetCurrentEvent(),
				pit.TeamNumber,
			)

			file, openErr := OpenWithPermissions(filepath.Join(JsonInDirectory, fileName+".json"))
			if openErr != nil {
				LogErrorf(openErr, "Problem creating %v", filepath.Join(JsonInDirectory, fileName+".json"))
			}
			defer file.Close()

			encodeErr := json.NewEncoder(file).Encode(&pit)
			if encodeErr != nil {
				LogErrorf(encodeErr, "Problem encoding %v", pit)
			}

			httpResponsef(writer, "Problem writing http response to JSON post request", "Processed %v\n", fileName)
		}
	} else {
		writer.WriteHeader(500)
		httpResponsef(writer, "Problem writing http response to JSON post request with insufficient authentication", "Not authenticated :(")
	}
}

// Handles requests to change the event key
func handleKeyChange(writer http.ResponseWriter, request *http.Request) {
	auth := getAuthFromCookies(request)
	if auth.IsAdmin() {
		requestBytes, readErr := io.ReadAll(request.Body)
		if readErr != nil {
			LogErrorf(readErr, "Problem reading %v", request.Body)
			return
		}

		newKey := string(requestBytes)

		if SetEventKey(newKey) {
			httpResponsef(writer, "Problem writing http response to successful event key change", "Successfully changed event key to %v\n", newKey)
		} else {
			httpResponsef(writer, "Problem writing http response to unsuccessful event key change", "There was a problem changing the event key to %v, make sure it's valid!\n", newKey)
		}
	} else if !auth.Authed {
		httpResponsef(writer, "Problem writing http response to unauthorized attempt to change event key", "Not successfully authenticated. Please ensure you have correct login details.\n")
	} else {
		httpResponsef(writer, "Problem writing http response to non-super attempt to change event key", "Not a super user. womp womp\n")
	}
}

// Handles requests for json
func handleScheduleRequest(writer http.ResponseWriter, request *http.Request) {
	schedPath := filepath.Join(CachedConfigs.RuntimeDirectory, "json")
	file, openErr := os.Open(schedPath)
	if openErr != nil {
		LogErrorf(openErr, "Problem opening %v", schedPath)
	}

	fileBytes, readErr := io.ReadAll(file)
	if readErr != nil {
		LogErrorf(readErr, "Problem reading %v", request.Body)
	}

	httpResponsef(writer, "Problem writing http response to schedule request", "%s", string(fileBytes))
}

// Handles logging in
func handleLoginRequest(writer http.ResponseWriter, request *http.Request) {
	var loginRequest LoginAttempt

	decodeErr := json.NewDecoder(request.Body).Decode(&loginRequest)
	if decodeErr != nil && !errors.Is(decodeErr, io.EOF) {
		LogErrorf(decodeErr, "Problem decoding %v", request.Body)
	}

	encryptedBytes, err := base64.StdEncoding.DecodeString(loginRequest.EncryptedPassword)
	if err != nil {
		LogErrorf(err, "Problem decoding %v", loginRequest.EncryptedPassword)
	}

	role, authenticated := Authenticate(encryptedBytes)

	if authenticated {
		uuid, _ := GetUUID(loginRequest.Username, true)
		cert, certErr := GetCertificate(loginRequest.Username, role)
		if certErr != nil {
			LogError(certErr, "Problem getting certificate for "+loginRequest.Username)
			writer.WriteHeader(http.StatusInternalServerError)
			httpResponsef(writer, "Problem writing http response to failed login", "Login failed")
			return
		}

		http.SetCookie(writer, &http.Cookie{
			Name:     "uuid",
			Value:    fmt.Sprintf("%v", uuid),
			Path:     "/",
			HttpOnly: true,
			Secure:   secureCookies,
			SameSite: http.SameSiteNoneMode,
		})
		http.SetCookie(writer, &http.Cookie{
			Name:     "certificate",
			Value:    fmt.Sprintf("%v", cert),
			Path:     "/",
			HttpOnly: true,
			Secure:   secureCookies,
			SameSite: http.SameSiteNoneMode,
		})

		if role == "super" {
			AddBadge(uuid, Badge{ID: string(Admin)})
			AddBadge(uuid, Badge{ID: string(Super)})
		} else if role == "admin" {
			AddBadge(uuid, Badge{ID: string(Admin)})
		}
	}

	// Role is not an auth credential; leaving as a response header for frontend convenience.
	writer.Header().Add("Role", role)

	httpResponsef(writer, "Problem writing http response to login request", "User accepted as: %s", role)
}

// Handles logging out by clearing auth cookies
func handleLogoutRequest(writer http.ResponseWriter, request *http.Request) {
	// clear uuid cookie
	http.SetCookie(writer, &http.Cookie{
		Name:     "uuid",
		Value:    "",
		Path:     "/",
		MaxAge:   -1,
		HttpOnly: true,
		Secure:   secureCookies,
		SameSite: http.SameSiteNoneMode,
	})

	// clear certificate cookie
	http.SetCookie(writer, &http.Cookie{
		Name:     "certificate",
		Value:    "",
		Path:     "/",
		MaxAge:   -1,
		HttpOnly: true,
		Secure:   secureCookies,
		SameSite: http.SameSiteNoneMode,
	})

	httpResponsef(writer, "Problem writing http response to logout request", "Logged out")
}

// Serves the public RSA key
func servePublicKey(writer http.ResponseWriter, request *http.Request) {
	writer.Header().Add("Content-Type", "application/x-pem-file")

	httpResponsef(writer, "Problem serving public key", "%v", GetPublicKey())
}

// Handles changing the google sheets id
func handleSheetChange(writer http.ResponseWriter, request *http.Request) {
	auth := getAuthFromCookies(request)
	if auth.IsAdmin() {
		requestBytes, readErr := io.ReadAll(request.Body)
		if readErr != nil {
			LogErrorf(readErr, "Problem reading %v", request.Body)
		}

		newID := string(requestBytes)

		response := UpdateSheetID(newID)

		httpResponsef(writer, "Problem writing http response to sheet change request", "%s", response)
	}
}

// Handles serving the schedule for one scouter
func serveScouterSchedule(writer http.ResponseWriter, request *http.Request) {
	requestBytes, readErr := io.ReadAll(request.Body)
	if readErr != nil {
		LogErrorf(readErr, "Problem reading %v", request.Body)
	}

	nameToLookup := string(requestBytes)

	response := RetrieveSingleScouter(nameToLookup, false)

	httpResponsef(writer, "Problem serving scouter schedule", "%s", response)
}

// Serves a theme's css files
func serveTheme(writer http.ResponseWriter, request *http.Request) {
	auth := getAuthFromCookies(request)

	if auth.Preflight {
		writer.WriteHeader(200)
		return
	}

	if !auth.Authed {
		writer.WriteHeader(401)
		httpResponsef(writer, "Could not get user theme", "Not authenticated :(")
		return
	}

	writer.Header().Set("Vary", "Cookie")
	writer.Header().Set("Cache-Control", "private, max-age=2, must-revalidate")
	writer.Header().Set("Content-Type", "text/css; charset=utf-8")

	// Optionally if you want to grab a theme independent of the user
	directTheme := request.Header.Get("theme")

	theme := GetTheme(auth.UUID)

	if directTheme != "" {
		allThemes, err := ListAllThemes()
		if err != nil {
			LogError(err, "Failed to fetch all themes: ")

			writer.WriteHeader(500)
			httpResponsef(writer, "Could not find specified theme", "An unexpected error occurred preventing validation of the theme name")
			return
		}

		// this prevents the client from deciding it wants just ANY file on our system (mucho bado)
		if slices.Contains(allThemes, directTheme) {
			theme = directTheme
		} else {
			writer.WriteHeader(404)
			httpResponsef(writer, "Could not find specified theme", "Theme %s does not exist.", directTheme)
			return
		}

	} else if theme == "" {
		theme = "Light"
	}

	writer.WriteHeader(200)
	http.ServeFile(writer, request, "run/themes/"+theme+".css")
}

// serves the current theme that the user is using
func getTheme(writer http.ResponseWriter, request *http.Request) {
	auth := getAuthFromCookies(request)

	if !auth.Authed {
		writer.WriteHeader(401)
		httpResponsef(writer, "Could not set specified theme", "Not authenticated :(")
		return
	}

	data := struct {
		Theme string `json:"theme"`
	}{
		Theme: GetTheme(auth.UUID),
	}

	writer.Header().Add("Content-Type", "application/json")
	encodeErr := json.NewEncoder(writer).Encode(data)
	if encodeErr != nil {
		LogErrorf(encodeErr, "Problem encoding %v", data)
	} else {
		writer.WriteHeader(200)
	}

}

// sets the theme of the authed user
func setTheme(writer http.ResponseWriter, request *http.Request) {
	auth := getAuthFromCookies(request)

	if !auth.Authed {
		writer.WriteHeader(401)
		httpResponsef(writer, "Could not set specified theme", "Not authenticated :(")
		return
	}

	requestBytes, err := io.ReadAll(request.Body)
	if err != nil {
		LogErrorf(err, "Problem reading %v", request.Body)
		writer.WriteHeader(500)
		return
	}

	var data map[string]interface{}
	err = json.Unmarshal(requestBytes, &data)
	if err != nil {
		LogErrorf(err, "Problem unmarshalling %v", requestBytes)
		writer.WriteHeader(400)
		httpResponsef(writer, "Could not set specified theme", "The json body coukd not be nnmarshalled")
		return
	}
	wantedTheme, ok := data["theme"].(string)
	if !ok {
		writer.WriteHeader(400)
		httpResponsef(writer, "Could not set specified theme", "Missing or invalid 'theme' field")
		return
	}

	if wantedTheme != "" {
		allThemes, err := ListAllThemes()
		if err != nil {
			LogError(err, "Failed to fetch all themes: ")

			writer.WriteHeader(500)
			httpResponsef(writer, "Could not set specified theme", "An unexpected error occurred preventing validation of the theme name")
			return
		}

		// Do the checking early when we set the theme
		if slices.Contains(allThemes, wantedTheme) {
			SetTheme(auth.UUID, wantedTheme)

			writer.WriteHeader(200)
			httpResponsef(writer, "Could set specified theme", "Successfully switched to \"%s\".", wantedTheme)
		} else {
			writer.WriteHeader(404)
			httpResponsef(writer, "Could not set specified theme", "Theme \"%s\" does not exist.", wantedTheme)
			return
		}
	}

}

// Serves a list of every theme
func handleThemesRequest(writer http.ResponseWriter, request *http.Request) {
	allThemes, err := ListAllThemes()
	if err != nil {
		LogError(err, "Failed to fetch all themes: ")

		writer.WriteHeader(500)
		httpResponsef(writer, "Could not fetch all themes", "An unexpected error occurred preventing the reading of the theme list")
		return
	}

	data := struct {
		Themes []string `json:"themes"`
	}{
		Themes: allThemes,
	}

	writer.Header().Add("Content-Type", "application/json")
	encodeErr := json.NewEncoder(writer).Encode(data)
	if encodeErr != nil {
		LogErrorf(encodeErr, "Problem encoding %v", allThemes)
	} else {
		writer.WriteHeader(200)
	}
}

// Handles adding schedules to a given scouter
func addIndividualSchedule(writer http.ResponseWriter, request *http.Request) {
	auth := getAuthFromCookies(request)
	if auth.IsAdmin() {
		requestBytes, readErr := io.ReadAll(request.Body)
		if readErr != nil {
			LogErrorf(readErr, "Problem reading %v", request.Body)
		}
		var requestStruct ScoutRanges

		nameToLookup := request.Header.Get("userInput")
		unmarshalErr := json.Unmarshal(requestBytes, &requestStruct)
		if unmarshalErr != nil {
			LogErrorf(unmarshalErr, "Error unmarshalling %v", requestBytes)
		}

		AddIndividualSchedule(nameToLookup, true, requestStruct)

		httpResponsef(writer, "Problem writing http response for individual schedule change request", "Successfully added schedule for %s", nameToLookup)
	}
}

// Handles requests for the various leaderboards
func serveLeaderboard(writer http.ResponseWriter, request *http.Request) {
	var lbType string

	wantedType := request.Header.Get("type")

	switch wantedType {
	case "HighScore":
		lbType = "highscore"
	case "LifeScore":
		lbType = "lifescore"
	default:
		lbType = "score"
	}

	leaderboard := GetLeaderboard(lbType)
	encodeErr := json.NewEncoder(writer).Encode(leaderboard)
	if encodeErr != nil {
		LogErrorf(encodeErr, "Problem encoding %v", leaderboard)
	}
}

// Handles requests to alter the leaderboard
func handleScoreChange(writer http.ResponseWriter, request *http.Request) {
	auth := getAuthFromCookies(request)

	if !(auth.Authed && (auth.Role == "admin" || auth.Role == "super")) {
		writer.WriteHeader(500)
		httpResponsef(writer, "Problem writing http response for score change request with insufficient authentication", "Not authenticated :(")
		return
	}

	requestBytes, readErr := io.ReadAll(request.Body)
	if readErr != nil {
		LogErrorf(readErr, "Problem reading %v", request.Body)
	}

	var requestStruct ModRequest

	unmarshalErr := json.Unmarshal(requestBytes, &requestStruct)
	if unmarshalErr != nil {
		LogErrorf(unmarshalErr, "Error unmarshalling %v", requestBytes)
	}

	ModifyUserScore(requestStruct.Name, requestStruct.Mod, requestStruct.By)

	httpResponsef(writer, "Problem writing http response for score change request", "Successfully modified score of %s", requestStruct.Name)
}

// A wrapper for http handler functions to allow them to perform with
// CORS (Cross-Origin Resource sharing), which is typically highly restricted by modern
// browsers, especially chromium-based ones.
// The okCode parameter exists because some requests require a 200 response even before acting. This is honestly just trial and error to determine.
func handleWithCORS(handler http.HandlerFunc, okCode bool) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		allowOrigin := CachedConfigs.FrontendDomain
		if r.Header.Get("Origin") != "" {
			allowOrigin = r.Header.Get("Origin")
		}
		w.Header().Set("Access-Control-Allow-Origin", allowOrigin)
		w.Header().Set("Access-Control-Allow-Methods", "*")
		w.Header().Set("Access-Control-Allow-Headers", "Content-Type, Authorization, username, uuid, displayName, Filename, userInput, color, type")
		w.Header().Set("Access-Control-Expose-Headers", "Role")
		w.Header().Set("Access-Control-Allow-Credentials", "true")

		if okCode {
			w.WriteHeader(200)
		}

		handler(w, r)
	}
}

// Serves the entire list of users
func serveUsersRequest(writer http.ResponseWriter, request *http.Request) {
	auth := getAuthFromCookies(request)
	if auth.IsAdmin() {
		users := GetAllUsers()
		encodeErr := json.NewEncoder(writer).Encode(GetAllUsers())
		if encodeErr != nil {
			LogErrorf(encodeErr, "Problem encoding %v", users)
		}
	}
}

// Handles the request for the scouters of a specific match
func serveMatchScouter(writer http.ResponseWriter, request *http.Request) {

	var match MatchInfoRequest
	decodeErr := json.NewDecoder(request.Body).Decode(&match)
	if decodeErr != nil {
		LogErrorf(decodeErr, "Problem decoding %v", request.Body)
	}

	httpResponsef(writer, "Problem serving scouter for a given match", "%s", GetNameFromWritten(match))
}

// Handles request for individual user information
func serveUserInfo(writer http.ResponseWriter, request *http.Request) {
	info := GetUserInfo(request.Header.Get("username"))

	auth := getAuthFromCookies(request)
	if auth.UUID != "" && UUIDToUser(auth.UUID) == request.Header.Get("username") {
		var accoladesNotified []AccoladeData
		for _, accolade := range info.Accolades {
			accoladesNotified = append(accoladesNotified, AccoladeData{Accolade: accolade.Accolade, Notified: true})
		}

		SetAccolades(auth.UUID, accoladesNotified)
	}

	encodeErr := json.NewEncoder(writer).Encode(info)
	if encodeErr != nil {
		LogErrorf(encodeErr, "Problem encoding %v", info)
	}

}

// Serves a specific type of user information, used in the admin user information editing on the frontend
func serveUserInfoForAdmins(writer http.ResponseWriter, request *http.Request) {
	auth := getAuthFromCookies(request)
	if !auth.IsAdmin() {
		writer.WriteHeader(500)
		httpResponsef(writer, "Problem writing http response to admin user info request with insufficient authentication", "Not authenticated :(")
		return
	}

	info := GetAdminUserInfo(request.Header.Get("uuid"))
	encodeErr := json.NewEncoder(writer).Encode(info)
	if encodeErr != nil {
		LogErrorf(encodeErr, "Problem encoding %v", info)
	}
}

// Handles requests to alter display names
func setDisplayName(writer http.ResponseWriter, request *http.Request) {
	auth := getAuthFromCookies(request)

	uuid, _ := GetUUID(request.Header.Get("username"), true)
	isUser := auth.UUID != "" && uuid == auth.UUID
	isAdmin := auth.Authed && (auth.Role == "admin" || auth.Role == "super")

	if isAdmin || isUser {
		SetDisplayName(request.Header.Get("username"), request.Header.Get("displayName"))

		info := GetUserInfo(request.Header.Get("username"))
		writer.WriteHeader(200)
		encodeErr := json.NewEncoder(writer).Encode(info)
		if encodeErr != nil {
			LogErrorf(encodeErr, "Problem encoding %v", info)
		}
	}
}

// Handles requests to alter profile pictures
func setPfp(writer http.ResponseWriter, request *http.Request) {
	auth := getAuthFromCookies(request)

	uuid, _ := GetUUID(request.Header.Get("username"), true)
	isUser := auth.UUID != "" && uuid == auth.UUID
	isAdmin := auth.IsAdmin()

	if isAdmin || isUser {
		SetPfp(request.Header.Get("username"), request.Header.Get("Filename"))
		requestBytes, err := io.ReadAll(request.Body)
		if err != nil {
			LogErrorf(err, "Problem reading %v", request.Body)
		}
		if WritePfp(requestBytes, request.Header.Get("Filename")) {
			writer.WriteHeader(200)
		} else {
			writer.WriteHeader(500)
		}
	}
}

// Handles additions of accolades from the frontend
func handleFrontendAdditions(writer http.ResponseWriter, request *http.Request) {
	auth := getAuthFromCookies(request)

	uuid, _ := GetUUID(request.Header.Get("username"), true)
	isUser := auth.UUID != "" && uuid == auth.UUID
	isAdmin := auth.IsAdmin()

	if isAdmin || isUser {
		var Additions FrontendAdds
		err := json.NewDecoder(request.Body).Decode(&Additions)
		if err != nil {
			LogErrorf(err, "Problem decoding %v", request.Body)
		}

		ConsumeFrontendAdditions(Additions, true)
	}
}

// Handles requests to alter leaderboard colors
func handleColorChange(writer http.ResponseWriter, request *http.Request) {
	auth := getAuthFromCookies(request)

	uuid, _ := GetUUID(request.Header.Get("username"), true)
	isUser := auth.UUID != "" && uuid == auth.UUID
	isAdmin := auth.IsAdmin()

	if isAdmin || isUser {
		SetColor(uuid, parseColor(request.Header.Get("color")))
	}
}

// Conversion method from the string header of the color to the const value index
func parseColor(colStr string) LBColor {
	switch colStr {
	case "green":
		return Green
	case "gold":
		return Gold
	}
	return Default
}

// Handles requests to add badges
func addBadge(writer http.ResponseWriter, request *http.Request) {
	auth := getAuthFromCookies(request)

	if !auth.IsAdmin() {
		writer.WriteHeader(500)
		httpResponsef(writer, "Problem writing http response for badge addition request with insufficient authentication", "Not authenticated :(")
		return
	}

	usernameToAdd := request.Header.Get("username")
	uuid, _ := GetUUID(usernameToAdd, true)

	var badge Badge
	decodeErr := json.NewDecoder(request.Body).Decode(&badge)
	if decodeErr != nil {
		LogErrorf(decodeErr, "Problem decoding %v", request.Body)
	}

	AddBadge(uuid, badge)

	httpResponsef(writer, "Problem writing http response for badge addition request", "Successfully added %s to %s", badge.ID, usernameToAdd)
}

// Handles requests to add badges
func setBadges(writer http.ResponseWriter, request *http.Request) {
	auth := getAuthFromCookies(request)

	if !auth.IsAdmin() {
		writer.WriteHeader(500)
		httpResponsef(writer, "Problem writing http response for badge config request with insufficient authentication", "Not authenticated :(")
		return
	}

	usernameToAdd := request.Header.Get("username")
	uuid, _ := GetUUID(usernameToAdd, true)

	var badges []Badge
	decodeErr := json.NewDecoder(request.Body).Decode(&badges)
	if decodeErr != nil {
		LogErrorf(decodeErr, "Problem decoding %v", request.Body)
	}

	SetBadges(uuid, badges)

	httpResponsef(writer, "Problem writing http response for badge addition request", "Successfully set badges of %s to %v", usernameToAdd, badges)
}

// A simple check for if the certificate is valid
func handleCertificateVerification(writer http.ResponseWriter, request *http.Request) {
	auth := getAuthFromCookies(request)

	if auth.Authed {
		writer.WriteHeader(200)
	} else {
		writer.WriteHeader(500)
	}
}

// Serves profile pictures
func handlePfpRequest(writer http.ResponseWriter, request *http.Request) {

	username := request.Header.Get("username")

	if username == "" {
		username = request.URL.Query().Get("username")
	}

	userInfo := GetUserInfo(username)

	if CheckForPfp(userInfo.Pfp) {
		http.ServeFile(writer, request, userInfo.Pfp)
	} else {
		http.ServeFile(writer, request, DefaultPfpPath)
	}
}

// Serves general information about the current event
func handleGeneralInfoRequest(writer http.ResponseWriter, request *http.Request) {
	httpResponsef(writer, "Problem writing response to general info request", `{"EventKey": "%v", "EventName": "%v"}`, GetCurrentEvent(), CachedConfigs.EventKeyName)
}

// Serves events.json
func handleEventsRequest(writer http.ResponseWriter, request *http.Request) {
	http.ServeFile(writer, request, "events.json")
}

// Serves the gallery image at the index passed in through the header
func handleGalleryRequest(writer http.ResponseWriter, request *http.Request) {
	ind, err := strconv.ParseInt(request.URL.Query().Get("index"), 10, 64)
	if err != nil {
		LogMessagef("Problem parsing %v as int", request.URL.Query().Get("index"))
	}

	http.ServeFile(writer, request, GetImage(int(ind)))

}

// Serves the spreadsheet link
func serveSpreadsheet(writer http.ResponseWriter, request *http.Request) {
	auth := getAuthFromCookies(request)

	if auth.Authed && (auth.Role == "1816" || auth.Role == "admin" || auth.Role == "super") {
		httpResponsef(writer, "Error serving spreadsheet", "https://docs.google.com/spreadsheets/d/"+CachedConfigs.SpreadSheetID)
	}
}

// A simple wrapper for http responses that handles formatting and errors
func httpResponsef(writer http.ResponseWriter, errDescription string, message string, args ...any) {
	_, err := fmt.Fprintf(writer, message, args...)

	if err != nil {
		LogError(err, errDescription)
	}
}

type RequestAuth struct {
	UUID        string
	Certificate string
	Username    string
	Role        string
	Authed      bool
	Preflight   bool
}

func (a RequestAuth) IsAdmin() bool {
	return a.Authed && (a.Role == "admin" || a.Role == "super")
}

func getAuthFromCookies(request *http.Request) RequestAuth {
	var auth RequestAuth

	// checks for preflight requests
	if request.Method == http.MethodOptions {
		auth.Preflight = true
		return auth
	}

	if c, err := request.Cookie("uuid"); err == nil && c != nil {
		auth.UUID = c.Value
	} else if err != nil && err != http.ErrNoCookie {
		LogError(err, "error getting request cookie 'uuid'")
	}

	if c, err := request.Cookie("certificate"); err == nil && c != nil {
		auth.Certificate = c.Value
	} else if err != nil && err != http.ErrNoCookie {
		LogError(err, "error getting request cookie 'certificate'")
	}

	if auth.UUID == "" || auth.Certificate == "" {
		return auth
	}

	role, ok := VerifyCertificate(auth.Certificate)
	auth.Username = UUIDToUser(auth.UUID)
	auth.Role = role
	auth.Authed = ok && auth.Username != ""

	return auth
}
