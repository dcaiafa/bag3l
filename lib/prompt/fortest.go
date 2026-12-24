package prompt

// SurveyErrorForTest returns err, an error of survey, as the prompts return it.
func SurveyErrorForTest(err error) error {
	return surveyError(err)
}
