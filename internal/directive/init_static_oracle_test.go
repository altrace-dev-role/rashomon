package directive

// The oracle of init_static_test.go: the declarations of 47c38977, before they
// were made static (RES-2), copied from git with git show and sed -n and
// renamed with the suffix Oracle. Each block names its path and lines. A test
// against these asks that the static form answers as the old form did; it
// costs the init gate nothing, which runs the rashomon binary, not this file.

import "github.com/altrace-dev-role/rashomon/internal/jsonscan"

// 47c38977:internal/directive/typed.go lines 362-394: typedPaths, renamed typedPathsOracle.
var typedPathsOracle = func() []jsonscan.Path {
	short := func(e ...string) jsonscan.Path {
		return jsonscan.Path{Elems: e, Max: 128, Mode: jsonscan.CaptureHead}
	}
	text := func(e ...string) jsonscan.Path {
		return jsonscan.Path{Elems: e, Max: maxTypedText, Mode: jsonscan.CaptureHead}
	}
	part := func(e ...string) jsonscan.Path {
		return jsonscan.Path{Elems: e, Mode: jsonscan.CapturePresence}
	}
	ps := make([]jsonscan.Path, pCount)
	ps[pType] = short("type")
	ps[pSubtype] = short("subtype")
	ps[pUUID] = short("uuid")
	ps[pParent] = short("parentUuid")
	ps[pIsMeta] = short("isMeta")
	ps[pSidechain] = short("isSidechain")
	ps[pCompactSummary] = short("isCompactSummary")
	ps[pOrigin] = part("origin")
	ps[pOriginKind] = short("origin", "kind")
	ps[pContent] = text("message", "content")
	ps[pContentPart] = part("message", "content", "[]")
	ps[pContentPartType] = short("message", "content", "[]", "type")
	ps[pContentPartText] = text("message", "content", "[]", "text")
	ps[pAttType] = short("attachment", "type")
	ps[pAttIsMeta] = short("attachment", "isMeta")
	ps[pAttOriginKind] = short("attachment", "origin", "kind")
	ps[pPrompt] = text("attachment", "prompt")
	ps[pPromptPart] = part("attachment", "prompt", "[]")
	ps[pPromptPartType] = short("attachment", "prompt", "[]", "type")
	ps[pPromptPartText] = text("attachment", "prompt", "[]", "text")
	return ps
}()
