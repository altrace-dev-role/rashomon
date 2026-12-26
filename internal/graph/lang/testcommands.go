package lang

// The words of the Ruby and PHP test commands the test gate names (package
// gateinfer), and the manifest it asks after. They are named here, where a
// language's words live, as MixManifest is, so that the gate writes none of
// its own. Each command is a row of shape's runner list.
var (
	RakeTest    = []string{"rake", "test"}
	PHPUnit     = []string{"phpunit"}
	ArtisanTest = []string{"php", "artisan", "test"}
)

// ComposerManifest is the build manifest of a Composer project.
const ComposerManifest = "composer.json"

// PestConfig is the config a Pest project has beside PHPUnit's.
const PestConfig = "tests/Pest.php"

// PHPUnitConfigs are the names PHPUnit reads its config by, in its order.
var PHPUnitConfigs = [2]string{"phpunit.xml", "phpunit.xml.dist"}
