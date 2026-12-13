package ldmlkeyboard

import "encoding/xml"

// The models hold the elements of [LDML keyboards].
// Each container holds its imports, which come before its other children.
//
// [LDML keyboards]: https://www.unicode.org/reports/tr35/tr35-keyboards.html

type ModelKeyboard struct {
	XMLName    xml.Name          `xml:"keyboard3"`
	Locale     string            `xml:"locale,attr"`
	ConformsTo string            `xml:"conformsTo,attr"`
	Locales    []ModelLocale     `xml:"locales>locale"`
	Info       ModelInfo         `xml:"info"`
	Settings   ModelSettings     `xml:"settings"`
	Displays   ModelDisplays     `xml:"displays"`
	Keys       ModelKeys         `xml:"keys"`
	Flicks     ModelFlicks       `xml:"flicks"`
	Forms      ModelForms        `xml:"forms"`
	Layers     []ModelLayers     `xml:"layers"`
	Variables  ModelVariables    `xml:"variables"`
	Transforms []ModelTransforms `xml:"transforms"`
}

type ModelImport struct {
	Base string `xml:"base,attr"`
	Path string `xml:"path,attr"`
}

type ModelLocale struct {
	ID string `xml:"id,attr"`
}

type ModelInfo struct {
	Name        string `xml:"name,attr"`
	Author      string `xml:"author,attr"`
	Layout      string `xml:"layout,attr"`
	Indicator   string `xml:"indicator,attr"`
	Attribution string `xml:"attribution,attr"`
}

type ModelSettings struct {
	Normalization string `xml:"normalization,attr"`
}

type ModelDisplays struct {
	Imports  []ModelImport  `xml:"import"`
	Displays []ModelDisplay `xml:"display"`
	Options  struct {
		BaseCharacter string `xml:"baseCharacter,attr"`
	} `xml:"displayOptions"`
}

type ModelDisplay struct {
	Output  string `xml:"output,attr"`
	KeyID   string `xml:"keyId,attr"`
	Display string `xml:"display,attr"`
}

type ModelKeys struct {
	Imports []ModelImport `xml:"import"`
	Keys    []ModelKey    `xml:"key"`
}

type ModelKey struct {
	ID                    string `xml:"id,attr"`
	FlickID               string `xml:"flickId,attr"`
	Gap                   string `xml:"gap,attr"`
	Output                string `xml:"output,attr"`
	LongPressKeyIDs       string `xml:"longPressKeyIds,attr"`
	LongPressDefaultKeyID string `xml:"longPressDefaultKeyId,attr"`
	MultiTapKeyIDs        string `xml:"multiTapKeyIds,attr"`
	Stretch               string `xml:"stretch,attr"`
	LayerID               string `xml:"layerId,attr"`
	Width                 string `xml:"width,attr"`
}

type ModelFlicks struct {
	Imports []ModelImport `xml:"import"`
	Flicks  []ModelFlick  `xml:"flick"`
}

type ModelFlick struct {
	ID       string `xml:"id,attr"`
	Segments []struct {
		Directions string `xml:"directions,attr"`
		KeyID      string `xml:"keyId,attr"`
	} `xml:"flickSegment"`
}

type ModelForms struct {
	Imports []ModelImport `xml:"import"`
	Forms   []ModelForm   `xml:"form"`
}

type ModelForm struct {
	ID        string `xml:"id,attr"`
	ScanCodes []struct {
		Codes string `xml:"codes,attr"`
	} `xml:"scanCodes"`
}

type ModelLayers struct {
	Imports        []ModelImport `xml:"import"`
	FormID         string        `xml:"formId,attr"`
	MinDeviceWidth string        `xml:"minDeviceWidth,attr"`
	Layers         []ModelLayer  `xml:"layer"`
}

type ModelLayer struct {
	ID        string `xml:"id,attr"`
	Modifiers string `xml:"modifiers,attr"`
	Rows      []struct {
		Keys string `xml:"keys,attr"`
	} `xml:"row"`
}

// ModelVariables holds the variables in order, as each may refer to those
// before it, and imports as variables named import.
type ModelVariables struct {
	Variables []ModelVariable `xml:",any"`
}

type ModelVariable struct {
	XMLName xml.Name
	ID      string `xml:"id,attr"`
	Value   string `xml:"value,attr"`
	Base    string `xml:"base,attr"`
	Path    string `xml:"path,attr"`
}

type ModelTransforms struct {
	Type    string        `xml:"type,attr"`
	Imports []ModelImport `xml:"import"`
	Groups  []ModelGroup  `xml:"transformGroup"`
}

type ModelGroup struct {
	Imports    []ModelImport    `xml:"import"`
	Transforms []ModelTransform `xml:"transform"`
	Reorders   []ModelReorder   `xml:"reorder"`
}

type ModelTransform struct {
	From string  `xml:"from,attr"`
	To   *string `xml:"to,attr"`
}

type ModelReorder struct {
	From         string `xml:"from,attr"`
	Before       string `xml:"before,attr"`
	Order        string `xml:"order,attr"`
	Tertiary     string `xml:"tertiary,attr"`
	TertiaryBase string `xml:"tertiaryBase,attr"`
	PreBase      string `xml:"preBase,attr"`
}
