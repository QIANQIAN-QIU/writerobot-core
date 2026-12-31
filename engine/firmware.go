package engine

import (
	"fmt"
	"regexp"
	"strconv"
	"strings"
)

// FirmwareParamDef mirrors models.firmware_params.FirmwareParamDef.
type FirmwareParamDef struct {
	Key         int     `json:"key"`
	Name        string  `json:"name"`
	Default     float64 `json:"default"`
	ValueType   string  `json:"value_type"` // int | float | bool | mask
	MinVal      float64 `json:"min_val"`
	MaxVal      float64 `json:"max_val"`
	Step        float64 `json:"step"`
	Suffix      string  `json:"suffix"`
	Description string  `json:"description"`
	Group       string  `json:"group"`
}

// FirmwareParamDefs reproduces FIRMWARE_PARAM_DEFS in the same order.
var FirmwareParamDefs = []FirmwareParamDef{
	{0, "步进脉冲时间", 3, "int", 3, 100, 1, "微秒", "设置每一步间隔时间，最小3微秒，建议10微秒", "步进电机"},
	{1, "步进电机除能延迟", 25, "int", 0, 255, 1, "毫秒", "设置成255将一直锁定电机", "步进电机"},
	{2, "反转步进脉冲", 0, "mask", 0, 7, 1, "", "反转步进脉冲掩码，设置轴反转位（00000ZYX）", "步进电机"},
	{3, "反转步进方向", 3, "mask", 0, 7, 1, "", "1反转X，2反转Y，3反转XY，4反转Z，5反转XZ，6反转YZ，7反转XYZ", "步进电机"},
	{4, "反转使能端口信号", 0, "bool", 0, 1, 1, "", "反转步进驱动使能端口信号", "步进电机"},
	{5, "反转限位开关信号", 1, "bool", 0, 1, 1, "", "反转限位开关IO口信号", "步进电机"},
	{6, "反转探针信号", 0, "bool", 0, 1, 1, "", "反转探针（对刀）IO口信号", "步进电机"},
	{10, "状态报告", 1, "mask", 0, 63, 1, "", "变更状态返回需要包含的数据，关闭某些数据可以提高返回速度", "报告与精度"},
	{11, "节点偏差", 0.01, "float", 0.001, 1.0, 0.001, "", "节点偏差", "报告与精度"},
	{12, "圆弧精度", 0.002, "float", 0.001, 0.1, 0.001, "毫米", "圆弧精度（毫米）", "报告与精度"},
	{13, "使用英寸", 0, "bool", 0, 1, 1, "", "位置坐标的单位设置，使用英寸反馈位置", "报告与精度"},
	{20, "软限位", 0, "bool", 0, 1, 1, "", "启用软限位来限制机器行程", "限位"},
	{21, "硬件限位", 0, "bool", 0, 1, 1, "", "当碰到限位开关后机器停止运动", "限位"},
	{22, "启用原点寻找", 1, "bool", 0, 1, 1, "", "机器将运动到碰到所有限位开关的位置上", "限位"},
	{23, "原点方向反转", 3, "mask", 0, 7, 1, "", "设置轴掩码来改变归位方向", "原点寻找"},
	{24, "原点二次确认速度", 200.0, "float", 1, 10000, 10, "毫米/分钟", "当碰到限位开关后，将用一个较慢的速度来移动到一个精确的位置", "原点寻找"},
	{25, "原点寻找速度", 2000.0, "float", 1, 30000, 100, "毫米/分钟", "快速寻找限位开关的速度", "原点寻找"},
	{26, "原点信号去抖动", 250, "int", 10, 1000, 10, "毫秒", "原点触发信号可能会抖动，提高延迟来去除抖动", "原点寻找"},
	{27, "回原点停止距离", 1.0, "float", 0.1, 10.0, 0.1, "毫米", "归位点坐标离限位器触发的距离", "原点寻找"},
	{30, "最大功率/最高主轴速度", 1000, "int", 0, 30000, 100, "", "某些写字机固件是舵机抬笔角度", "主轴/激光"},
	{31, "最小功率/最小主轴速度", 0, "int", 0, 30000, 100, "", "某些写字机固件是舵机落笔角度", "主轴/激光"},
	{32, "激光模式", 0, "bool", 0, 1, 1, "", "激光模式开关", "主轴/激光"},
	{100, "X轴步/毫米", 80.0, "float", 1, 1000, 1, "步/毫米", "X轴每毫米所需步数", "步数/毫米"},
	{101, "Y轴步/毫米", 80.0, "float", 1, 1000, 1, "步/毫米", "Y轴每毫米所需步数", "步数/毫米"},
	{102, "Z轴步/毫米", 80.0, "float", 1, 1000, 1, "步/毫米", "Z轴每毫米所需步数", "步数/毫米"},
	{110, "X轴最大速度", 12000.0, "float", 1, 30000, 100, "毫米/分钟", "X轴最大速度", "最大速度"},
	{111, "Y轴最大速度", 12000.0, "float", 1, 30000, 100, "毫米/分钟", "Y轴最大速度", "最大速度"},
	{112, "Z轴最大速度", 10000.0, "float", 1, 30000, 100, "毫米/分钟", "Z轴最大速度", "最大速度"},
	{120, "X轴加速度", 3000.0, "float", 1, 50000, 100, "毫米/秒²", "X轴加速度", "加速度"},
	{121, "Y轴加速度", 3000.0, "float", 1, 50000, 100, "毫米/秒²", "Y轴加速度", "加速度"},
	{122, "Z轴加速度", 8000.0, "float", 1, 50000, 100, "毫米/秒²", "Z轴加速度", "加速度"},
	{130, "X轴最大行程", 300.0, "float", 1, 5000, 10, "毫米", "X轴最大行程", "最大行程"},
	{131, "Y轴最大行程", 300.0, "float", 1, 5000, 10, "毫米", "Y轴最大行程", "最大行程"},
	{132, "Z轴最大行程", 300.0, "float", 1, 5000, 10, "毫米", "Z轴最大行程", "最大行程"},
}

// FirmwareParamGroups returns group names in declaration order.
func FirmwareParamGroups() []string {
	var groups []string
	seen := map[string]bool{}
	for _, d := range FirmwareParamDefs {
		if !seen[d.Group] {
			seen[d.Group] = true
			groups = append(groups, d.Group)
		}
	}
	return groups
}

var reFirmwareParam = regexp.MustCompile(`^\$(\d+)\s*=\s*([\d.]+)`)

// ParseFirmwareParams parses GRBL `$$` output lines (`$100=80.000`).
func ParseFirmwareParams(lines []string) map[int]float64 {
	out := map[int]float64{}
	for _, line := range lines {
		m := reFirmwareParam.FindStringSubmatch(strings.TrimSpace(line))
		if m == nil {
			continue
		}
		k, _ := strconv.Atoi(m[1])
		v, err := strconv.ParseFloat(m[2], 64)
		if err == nil {
			out[k] = v
		}
	}
	return out
}

// FormatFirmwareParamCommand mirrors HardwareWorker.write_firmware_param:
// integer-valued numbers are written without a decimal part, others via Go's
// shortest float representation.
func FormatFirmwareParamCommand(key int, value float64) string {
	if value == float64(int(value)) {
		return fmt.Sprintf("$%d=%d", key, int(value))
	}
	return fmt.Sprintf("$%d=%g", key, value)
}
