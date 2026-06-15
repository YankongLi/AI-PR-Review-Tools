package review

import (
	"os"
	"sync"

	"gopkg.in/yaml.v3"
)

const defaultReviewSkillsPath = "skills/review-skills.yaml"

var (
	skillDefinitionsOnce sync.Once
	skillDefinitions     []ReviewSkillDefinition
)

type ReviewSkillDefinition struct {
	ID          ReviewSkill `json:"id" yaml:"id"`
	Label       string      `json:"label" yaml:"label"`
	Description string      `json:"description" yaml:"description"`
	Instruction string      `json:"-" yaml:"instruction"`
	Default     bool        `json:"default" yaml:"default"`
}

type reviewSkillFile struct {
	Skills []ReviewSkillDefinition `yaml:"skills"`
}

func ReviewSkillDefinitions() []ReviewSkillDefinition {
	skillDefinitionsOnce.Do(func() {
		path := os.Getenv("REVIEW_SKILLS_FILE")
		if path == "" {
			path = defaultReviewSkillsPath
		}

		definitions, err := LoadReviewSkillDefinitions(path)
		if err != nil || len(definitions) == 0 {
			definitions = fallbackReviewSkillDefinitions()
		}
		skillDefinitions = definitions
	})

	return copySkillDefinitions(skillDefinitions)
}

func LoadReviewSkillDefinitions(path string) ([]ReviewSkillDefinition, error) {
	data, err := os.ReadFile(path)
	if err != nil {
		return nil, err
	}

	var file reviewSkillFile
	if err := yaml.Unmarshal(data, &file); err != nil {
		return nil, err
	}

	result := make([]ReviewSkillDefinition, 0, len(file.Skills))
	seen := make(map[ReviewSkill]struct{}, len(file.Skills))
	for _, definition := range file.Skills {
		if definition.ID == "" {
			continue
		}
		if _, ok := seen[definition.ID]; ok {
			continue
		}
		seen[definition.ID] = struct{}{}
		result = append(result, definition)
	}
	return result, nil
}

func ReviewSkillDefinitionByID(skill ReviewSkill) (ReviewSkillDefinition, bool) {
	for _, definition := range ReviewSkillDefinitions() {
		if definition.ID == skill {
			return definition, true
		}
	}
	return ReviewSkillDefinition{}, false
}

func fallbackReviewSkillDefinitions() []ReviewSkillDefinition {
	return []ReviewSkillDefinition{
		{
			ID:          SkillCodeReview,
			Label:       "代码审查",
			Description: "逻辑、边界、错误处理",
			Instruction: "Focus on correctness, edge cases, error handling, maintainability, and concrete code review findings.",
			Default:     true,
		},
		{
			ID:          SkillSecurityReview,
			Label:       "安全审查",
			Description: "权限、注入、敏感信息",
			Instruction: "Focus on authentication, authorization, injection, secret exposure, unsafe data handling, and security regressions.",
			Default:     true,
		},
		{
			ID:          SkillTestSuggestion,
			Label:       "测试建议",
			Description: "回归、边界、失败路径",
			Instruction: "Focus on missing regression, integration, boundary, and failure-path tests.",
			Default:     true,
		},
		{
			ID:          SkillPerformanceReview,
			Label:       "性能审查",
			Description: "IO、内存、并发、扩展性",
			Instruction: "Focus on inefficient algorithms, excessive IO/API calls, memory growth, concurrency pressure, and scalability risks.",
			Default:     false,
		},
	}
}

func copySkillDefinitions(definitions []ReviewSkillDefinition) []ReviewSkillDefinition {
	return append([]ReviewSkillDefinition(nil), definitions...)
}
