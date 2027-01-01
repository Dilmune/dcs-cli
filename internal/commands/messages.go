package commands

const (
	messageUnexpectedArgument       = "Unexpected argument %q. Nothing was run."
	messageUnexpectedDeployArgument = "Unexpected argument %q. Nothing was deployed."
	hintServerArgument              = "If %s is a server name or ID, run:\n  %s"
	hintDeployBranch                = "To deploy the %s branch, run:\n  %s"
	hintSeeHelp                     = "Run '%s --help' to see what it accepts."

	messageProjectNotJSON    = ".dcs.json is not valid JSON (line %d, column %d). Nothing was run."
	messageProjectWrongType  = "%s in .dcs.json must be text. Nothing was run."
	messageProjectNotObject  = ".dcs.json must be a JSON object. Nothing was run."
	messageProjectUnreadable = "Cannot read .dcs.json: %s. Nothing was run."
	hintProjectRewrite       = "File: %s\n  Fix the file, or run 'dcs init' to write it again."
	hintProjectCheckAccess   = "File: %s\n  Check that it is a file you can read, then try again."
	hintProjectPickServer    = "\n  Or pass --server to choose a server without this file."

	urlPlaceholder     = "<url>"
	messageOtherServer = "DCS_API_URL is set to a different server. Nothing was saved."
	hintOtherServer    = "To log in to your saved server, unset DCS_API_URL.\n  To use the new one, save it first, then run 'dcs login':\n  dcs config set api_url %s"

	messageInvalidEnvURL   = "DCS_API_URL is not a valid API URL. Nothing was saved."
	hintInvalidEnvURL      = "Unset it, or set it to a full address such as https://api.dilmune.com.\n  Then run 'dcs login'."
	messageInvalidSavedURL = "The saved API URL is not valid. Nothing was saved."
	hintInvalidSavedURL    = "Set it again, then run 'dcs login':\n  dcs config set api_url https://api.dilmune.com"

	messageKeyRejected       = "That API key was rejected. Nothing was saved."
	hintKeyRejected          = "Copy the key again, or create a new one in the portal under\n  Settings, API Keys. Then run 'dcs login'."
	messageLoginNoConnection = "Could not connect to %s. Nothing was saved."
	hintLoginNoConnection    = "Check your internet connection, then run 'dcs login' again."
	messageLoginServerError  = "Dilmune had a server error and could not check the key. Nothing was saved."
	hintLoginServerError     = "Wait a moment and run 'dcs login' again. Status: status.dilmune.com"
	messageLoginUnreadable   = "Could not read the reply while checking the key. Nothing was saved."
	hintLoginUnreadable      = "Check any proxy or Wi-Fi sign-in page and update dcs, then run 'dcs login'."

	valueHidden      = "(hidden)"
	valueEmpty       = "(empty)"
	hintHiddenValues = "Values are hidden. Show all with --show-values, or one with 'dcs env get KEY'."

	messageAccountUnknown  = "Account unknown"
	noteKeyFromEnvironment = " · key from DCS_API_KEY"
)
