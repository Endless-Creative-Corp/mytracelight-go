package rasp

// Location is where an input was found.
type Location string

const (
	LocationQuery  Location = "query"
	LocationPath   Location = "path"
	LocationHeader Location = "header"
	LocationCookie Location = "cookie"
	LocationForm   Location = "form"
	LocationJSON   Location = "json"
	LocationBody   Location = "body"
)

type scope uint8

const (
	// scopeInput: path, query, form, JSON and text bodies, cookies and the headers of Config.InspectHeaders.
	scopeInput scope = iota
	// scopeAnyHeader: input plus every non-credential header (Log4Shell, Shellshock).
	scopeAnyHeader
	// scopeUserAgent: the User-Agent header only.
	scopeUserAgent
	// scopeSink: raised by sink checks, never by request inspection.
	scopeSink
	// scopeDecoy: raised by the decoy checks.
	scopeDecoy
)

type ruleDef struct {
	ID       string
	Category Category
	Severity string
	Score    uint8
	scope    scope
	cat      int
	det      func(t string) (int, int)
}

// RuleInfo describes a rule.
type RuleInfo struct {
	ID       string
	Category Category
	Severity string
	Score    uint8
	Sink     bool
}

const (
	rSQLiUnion = iota
	rSQLiTautology
	rSQLiStacked
	rSQLiTime
	rSQLiSchema
	rSQLiComment
	rXSSScript
	rXSSHandler
	rXSSJSURI
	rXSSDOM
	rXSSDataURI
	rTravSensitive
	rTravDeep
	rTravNull
	rCmdChain
	rCmdReverse
	rCmdShellshock
	rSSRFMetadata
	rSSRFInternal
	rSSRFScheme
	rJNDI
	rSSTI
	rXXE
	rScanner
	rSinkSQL
	rSinkShell
	rSinkBinary
	rSinkArgument
	rSinkPathEscape
	rSinkPathNull
	rSinkSSRFInternal
	rSinkSSRFMetadata
	rDecoyPath
	rDecoyCredential
	numRules
)

func def(id string, c Category, sev string, score uint8, sc scope, det func(string) (int, int)) ruleDef {
	return ruleDef{ID: id, Category: c, Severity: sev, Score: score, scope: sc, cat: categoryIndex(c), det: det}
}

var rules = [numRules]ruleDef{
	rSQLiUnion:        def("sqli.union_select", CategorySQLi, "high", 80, scopeInput, detSQLiUnion),
	rSQLiTautology:    def("sqli.tautology", CategorySQLi, "high", 70, scopeInput, detSQLiTautology),
	rSQLiStacked:      def("sqli.stacked_query", CategorySQLi, "high", 85, scopeInput, detSQLiStacked),
	rSQLiTime:         def("sqli.time_based", CategorySQLi, "high", 75, scopeInput, detSQLiTime),
	rSQLiSchema:       def("sqli.schema_probe", CategorySQLi, "high", 75, scopeInput, detSQLiSchema),
	rSQLiComment:      def("sqli.comment_terminator", CategorySQLi, "medium", 55, scopeInput, detSQLiComment),
	rXSSScript:        def("xss.script_tag", CategoryXSS, "high", 70, scopeInput, detXSSScript),
	rXSSHandler:       def("xss.event_handler", CategoryXSS, "high", 70, scopeInput, detXSSHandler),
	rXSSJSURI:         def("xss.javascript_uri", CategoryXSS, "medium", 55, scopeInput, detXSSJSURI),
	rXSSDOM:           def("xss.dom_sink", CategoryXSS, "medium", 50, scopeInput, detXSSDOM),
	rXSSDataURI:       def("xss.data_uri", CategoryXSS, "medium", 50, scopeInput, detXSSDataURI),
	rTravSensitive:    def("traversal.sensitive_file", CategoryPathTraversal, "high", 85, scopeInput, detTravSensitive),
	rTravDeep:         def("traversal.deep", CategoryPathTraversal, "medium", 50, scopeInput, detTravDeep),
	rTravNull:         def("traversal.null_byte", CategoryPathTraversal, "medium", 55, scopeInput, detTravNull),
	rCmdChain:         def("cmdi.shell_chain", CategoryCmdInjection, "high", 80, scopeInput, detCmdChain),
	rCmdReverse:       def("cmdi.reverse_shell", CategoryCmdInjection, "critical", 90, scopeInput, detCmdReverse),
	rCmdShellshock:    def("cmdi.shellshock", CategoryCmdInjection, "critical", 90, scopeAnyHeader, detShellshock),
	rSSRFMetadata:     def("ssrf.cloud_metadata", CategorySSRF, "high", 80, scopeInput, detSSRFMetadata),
	rSSRFInternal:     def("ssrf.internal_target", CategorySSRF, "medium", 60, scopeInput, detSSRFInternal),
	rSSRFScheme:       def("ssrf.dangerous_scheme", CategorySSRF, "medium", 60, scopeInput, detSSRFScheme),
	rJNDI:             def("jndi.lookup", CategoryJNDI, "critical", 95, scopeAnyHeader, nil),
	rSSTI:             def("ssti.expression", CategoryTemplateInjection, "high", 75, scopeInput, detSSTI),
	rXXE:              def("xxe.external_entity", CategoryXXE, "high", 80, scopeInput, detXXE),
	rScanner:          def("scanner.user_agent", CategoryScanner, "low", 20, scopeUserAgent, detScanner),
	rSinkSQL:          def("sqli.sink_structure", CategorySQLi, "critical", 95, scopeSink, nil),
	rSinkShell:        def("cmdi.sink_shell", CategoryCmdInjection, "critical", 95, scopeSink, nil),
	rSinkBinary:       def("cmdi.sink_binary", CategoryCmdInjection, "high", 85, scopeSink, nil),
	rSinkArgument:     def("cmdi.sink_argument", CategoryCmdInjection, "medium", 60, scopeSink, nil),
	rSinkPathEscape:   def("traversal.sink_escape", CategoryPathTraversal, "critical", 90, scopeSink, nil),
	rSinkPathNull:     def("traversal.sink_null_byte", CategoryPathTraversal, "high", 80, scopeSink, nil),
	rSinkSSRFInternal: def("ssrf.sink_internal", CategorySSRF, "high", 85, scopeSink, nil),
	rSinkSSRFMetadata: def("ssrf.sink_metadata", CategorySSRF, "critical", 95, scopeSink, nil),
	rDecoyPath:        def("decoy.path", CategoryDecoy, "critical", 100, scopeDecoy, nil),
	rDecoyCredential:  def("decoy.credential", CategoryDecoy, "critical", 100, scopeDecoy, nil),
}

// Rules lists the detection rules. The decoy rules are not included: they only compare hashes.
func Rules() []RuleInfo {
	out := make([]RuleInfo, 0, len(rules))
	for _, r := range rules {
		if r.scope == scopeDecoy {
			continue
		}
		out = append(out, RuleInfo{ID: r.ID, Category: r.Category, Severity: r.Severity, Score: r.Score, Sink: r.scope == scopeSink})
	}
	return out
}
