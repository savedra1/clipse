package config

import (
	"encoding/json"
	"fmt"
	"os"
	"slices"
	"time"

	"github.com/savedra1/clipse/utils"
)

/* File contains logic for parsing the clipboard history.
- fileName defined in constants.go
- dirName defined in constants.go
*/

type ClipboardItem struct {
	Value    string `json:"value"`
	Recorded string `json:"recorded"`
	FilePath string `json:"filePath"`
	Pinned   bool   `json:"pinned"`
}

type ClipboardHistory struct {
	ClipboardHistory []ClipboardItem `json:"clipboardHistory"`
}

func initHistoryFile() error {
	/* Used to create the clipboard_history.json file
	in relative path.
	*/
	_, err := os.Stat(ClipseConfig.HistoryFilePath) // File already exist?
	if os.IsNotExist(err) {
		baseConfig := ClipboardHistory{
			ClipboardHistory: []ClipboardItem{},
		}

		jsonData, err := json.MarshalIndent(baseConfig, "", "    ")
		if err != nil {
			return err
		}

		if !utils.DiskspaceAvailable(ClipseConfig.HistoryFilePath, len(jsonData)) {
			return fmt.Errorf("not enough disk space to init history file")
		}

		if err = os.WriteFile(ClipseConfig.HistoryFilePath, jsonData, 0644); err != nil {
			utils.LogERROR(fmt.Sprintf("Failed to create %s", ClipseConfig.HistoryFilePath))
			return err
		}
		return nil
	}

	if err != nil {
		utils.LogERROR("Unable to check if history file exists. Please update binary permissions.")
		return err
	}
	return nil
}

func GetHistory() []ClipboardItem {
	data, changed := activeHistory()
	if changed {
		utils.HandleError(WriteUpdate(data))
	}
	return data.ClipboardHistory
}

// Filter a single snapshot so displayed positions and moves agree even when
// several entries expire together. The caller decides when to persist it.
func activeHistory() (ClipboardHistory, bool) {
	data := fileContents()
	if ClipseConfig.DeleteAfter <= 0 {
		return data, false
	}
	now, err := time.Parse(utils.DateLayout, utils.GetTime())
	if err != nil {
		utils.LogERROR("Could not convert the current time string to a time object")
		return data, false
	}
	cutoff := now.Add(-time.Duration(ClipseConfig.DeleteAfter) * time.Second)
	count := len(data.ClipboardHistory)
	data.ClipboardHistory = slices.DeleteFunc(data.ClipboardHistory, func(item ClipboardItem) bool {
		if item.Pinned {
			return false
		}
		recorded, err := time.Parse(utils.DateLayout, item.Recorded)
		if err != nil {
			utils.LogERROR(fmt.Sprintf("Could not parse the date string: %s", item.Recorded))
			return false
		}
		return recorded.Before(cutoff)
	})
	return data, len(data.ClipboardHistory) != count
}

func fileContents() ClipboardHistory {
	file, err := os.OpenFile(ClipseConfig.HistoryFilePath, os.O_RDWR|os.O_CREATE, 0644)
	utils.HandleError(err)
	defer file.Close()

	var data ClipboardHistory

	utils.HandleError(json.NewDecoder(file).Decode(&data))

	return data
}

func WriteUpdate(data ClipboardHistory) error {
	updatedJSON, err := json.Marshal(data)
	if err != nil {
		return fmt.Errorf("failed to marshal JSON: %w", err)
	}

	if !utils.DiskspaceAvailable(ClipseConfig.HistoryFilePath, len(updatedJSON)) {
		utils.LogERROR("not enough disk space available to store clipboard content")
		return nil
	}

	if err := os.WriteFile(ClipseConfig.HistoryFilePath, updatedJSON, 0644); err != nil {
		return fmt.Errorf("failed writing to file: %w", err)
	}

	return nil
}

func DeleteItems(timeStamps []string) error {
	data := fileContents()
	updatedData := []ClipboardItem{}

	toDelete := make(map[string]bool)
	for _, ts := range timeStamps {
		toDelete[ts] = true
	}
	for _, item := range data.ClipboardHistory {
		if toDelete[item.Recorded] {
			if item.FilePath == "null" {
				continue
			}
			if err := utils.DeleteImage(item.FilePath); err != nil {
				utils.LogERROR(fmt.Sprintf("failed to delete image file | %s", item.FilePath))
			}
			continue
		}
		updatedData = append(updatedData, item)
	}
	updatedFile := ClipboardHistory{
		ClipboardHistory: updatedData,
	}
	return WriteUpdate(updatedFile)

}

func ClearHistory(clearType string) error {
	var data ClipboardHistory
	switch clearType {
	case "all":
		data = ClipboardHistory{
			ClipboardHistory: []ClipboardItem{},
		}
		if err := utils.DeleteAllImages(ClipseConfig.TempDirPath); err != nil {
			utils.LogERROR(fmt.Sprintf("could not delete all images: %s", err))
		}
	case "images":
		data = ClipboardHistory{
			ClipboardHistory: TextItems(),
		}
		if err := utils.DeleteAllImages(ClipseConfig.TempDirPath); err != nil {
			utils.LogERROR(fmt.Sprintf("could not read file dir: %s", err))
		}
	case "text":
		data = ClipboardHistory{
			ClipboardHistory: imageItems(),
		}
	default:
		data = ClipboardHistory{
			ClipboardHistory: pinnedItems(),
		}
	}
	return WriteUpdate(data)

}

func pinnedItems() []ClipboardItem {
	pinnedItems := []ClipboardItem{}
	history := GetHistory()
	for _, item := range history {
		if item.Pinned {
			pinnedItems = append(pinnedItems, item)
		}
	}
	return pinnedItems
}

func imageItems() []ClipboardItem {
	images := []ClipboardItem{}
	history := GetHistory()
	for _, item := range history {
		if item.FilePath != "null" {
			images = append(images, item)
		}
	}
	return images
}

func TextItems() []ClipboardItem {
	textItems := []ClipboardItem{}
	history := GetHistory()
	for _, item := range history {
		if item.FilePath == "null" {
			textItems = append(textItems, item)
		}
	}
	return textItems
}

func AddClipboardItem(text, fp string) error {
	data := fileContents()
	item := ClipboardItem{
		Value:    utils.SanitizeChars(text),
		Recorded: utils.GetTime(),
		FilePath: fp,
		Pinned:   false,
	}

	if !ClipseConfig.AllowDuplicates {
		duplicates, isPinned := duplicateItems(data.ClipboardHistory, item)
		data.ClipboardHistory = removeDuplicates(data.ClipboardHistory, duplicates)
		item.Pinned = isPinned
	}

	// Append the new item to the beginning of the array to appear at top of list
	data.ClipboardHistory = append([]ClipboardItem{item}, data.ClipboardHistory...)

	if len(data.ClipboardHistory) > ClipseConfig.MaxHistory {
		for i := len(data.ClipboardHistory) - 1; i >= 0; i-- {
			// remove the first unpinned entry starting with the oldest
			if !data.ClipboardHistory[i].Pinned {
				// If this is an image, we need to clean it
				if data.ClipboardHistory[i].FilePath != "null" {
					err := utils.DeleteImage(data.ClipboardHistory[i].FilePath)
					if err != nil {
						utils.LogERROR(fmt.Sprintf("failed to delete image file: %s", data.ClipboardHistory[i].FilePath))
					}
				}
				data.ClipboardHistory = append(data.ClipboardHistory[:i], data.ClipboardHistory[i+1:]...)
				break
			}
		}
	}
	return WriteUpdate(data)
}

// MoveClipboardItem moves an entry between one-based positions in the full
// history without copying it to the system clipboard or changing its metadata.
func MoveClipboardItem(from, to int) error {
	data, changed := activeHistory()
	items := data.ClipboardHistory
	if from < 1 || to < 1 || from > len(items) || to > len(items) {
		return fmt.Errorf("invalid history position: got %d entries, use -output-all indexed to list them", len(items))
	}
	if from == to && !changed {
		return nil
	}
	from--
	to--
	item := items[from]
	if from < to {
		copy(items[from:to], items[from+1:to+1])
	} else {
		copy(items[to+1:from+1], items[to:from])
	}
	items[to] = item
	return WriteUpdate(data)
}

func RemoveClipboardItem(index int) error {
	data := fileContents()
	newData := ClipboardHistory{}

	for i, item := range data.ClipboardHistory {
		if i != index {
			newData.ClipboardHistory = append(newData.ClipboardHistory, item)
		}
	}

	return WriteUpdate(newData)
}

func duplicateItems(currentHistory []ClipboardItem, newItem ClipboardItem) ([]string, bool) {
	isPinned := false
	timestamps := []string{}

	for _, item := range currentHistory {
		if isItemDuplicate(item, newItem) {
			timestamps = append(timestamps, item.Recorded)
			if item.Pinned {
				isPinned = true
			}
		}
	}

	return timestamps, isPinned
}

func isItemDuplicate(item, newItem ClipboardItem) bool {
	if item.FilePath == "null" && newItem.FilePath == "null" {
		return item.Value == newItem.Value
	}
	if item.FilePath != "null" && newItem.FilePath != "null" {
		return utils.GetImgIdentifier(item.Value) == utils.GetImgIdentifier(newItem.Value)
	}
	return false
}

func removeDuplicates(clipboardHistory []ClipboardItem, duplicates []string) []ClipboardItem {
	toDelete := make(map[string]bool)
	for _, ts := range duplicates {
		toDelete[ts] = true
	}
	updatedHistory := []ClipboardItem{}
	for _, item := range clipboardHistory {
		if !toDelete[item.Recorded] {
			updatedHistory = append(updatedHistory, item)
			continue
		}

		if item.FilePath != "null" {
			if err := utils.DeleteImage(item.FilePath); err != nil {
				utils.LogERROR(fmt.Sprintf("failed to delete image | %s | %s", item.FilePath, err))
			}
		}
	}
	return updatedHistory
}

// This pins and unpins an item in the clipboard
func TogglePinClipboardItem(timeStamp string) (bool, error) {
	data := fileContents()
	var pinned bool

	for i, item := range data.ClipboardHistory {
		if item.Recorded == timeStamp {
			// Toggle the pinned state
			data.ClipboardHistory[i].Pinned = !item.Pinned
			pinned = item.Pinned
			break
		}
	}

	if err := WriteUpdate(data); err != nil {
		return pinned, err
	}
	return pinned, nil
}

func SanitizeHistory() error {
	data := fileContents()
	newData := ClipboardHistory{}

	for _, item := range data.ClipboardHistory {
		if item.FilePath != "null" {
			_, err := os.Stat(item.FilePath)
			if os.IsNotExist(err) {
				continue
			}
			newData.ClipboardHistory = append(newData.ClipboardHistory, item)
			continue
		}

		item.Value = utils.SanitizeChars(item.Value)
		newData.ClipboardHistory = append(newData.ClipboardHistory, item)
	}

	return WriteUpdate(newData)
}
