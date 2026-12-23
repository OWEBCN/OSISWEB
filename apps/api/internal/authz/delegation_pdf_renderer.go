package authz

import (
	"bytes"
	"context"
	"errors"
	"fmt"
	"strings"
	"unicode"
	"unicode/utf8"

	"github.com/pdfcpu/pdfcpu/pkg/api"
	"github.com/pdfcpu/pdfcpu/pkg/pdfcpu/model"
	"github.com/signintech/gopdf"
)

const (
	MaxDelegationPDFSourceBytes = 256 * 1024
	MaxDelegationPDFOutputBytes = 8 * 1024 * 1024
	MaxDelegationPDFFontBytes = 16 * 1024 * 1024
	MaxDelegationPDFEvents = 5000
	delegationPDFPageWidth = 595.0
	delegationPDFPageHeight = 842.0
	delegationPDFLeft = 40.0
	delegationPDFRight = 40.0
	delegationPDFTop = 42.0
	delegationPDFBottom = 42.0
	delegationPDFLineHeight = 13.0
)

var ErrDelegationPDFFontRequired = errors.New("a Unicode TrueType font is required for delegation PDF export")

// GoPDFRenderer uses the maintained signintech/gopdf generator. Font bytes are
// injected by the caller so deployment paths and font licensing are explicit;
// no runtime downloads or provider-specific filesystem assumptions are made.
type GoPDFRenderer struct {
	FontData []byte
}

func (r GoPDFRenderer) Render(ctx context.Context, document DelegationPDFDocument) ([]byte, error) {
	if err := ctx.Err(); err != nil {
		return nil, err
	}
	if len(r.FontData) == 0 {
		return nil, ErrDelegationPDFFontRequired
	}
	if len(r.FontData) > MaxDelegationPDFFontBytes {
		return nil, errors.New("Unicode PDF font exceeds the bounded font size")
	}
	if len(document.Items) > MaxDelegationPDFExportRecords {
		return nil, ErrDelegationExportTooManyRecords
	}
	if document.GeneratedAt.IsZero() || !isUUIDLike(strings.TrimSpace(document.ActorUserID)) ||
		!isUUIDLike(strings.TrimSpace(document.Filter.GrantPeriodID)) {
		return nil, ErrInvalidDelegationHistoryFilter
	}

	textBlocks := make([][]string, 0, len(document.Items)+1)
	headerLines := []string{
		"OWEB - RIWAYAT DELEGASI",
		"Dibuat: "+document.GeneratedAt.Format("02-01-2006 15:04:05 MST"),
		"Periode: "+document.Filter.GrantPeriodID,
		"Status: "+document.Filter.Status,
	}
	if document.Filter.CreatedFrom != nil {
		headerLines = append(headerLines, "Dibuat sejak: "+document.Filter.CreatedFrom.Format("02-01-2006 15:04:05 MST"))
	}
	if document.Filter.CreatedUntil != nil {
		headerLines = append(headerLines, "Dibuat sebelum: "+document.Filter.CreatedUntil.Format("02-01-2006 15:04:05 MST"))
	}
	headerLines = append(headerLines, strings.Repeat("-", 72))
	textBlocks = append(textBlocks, headerLines)

	seen := make(map[string]struct{}, len(document.Items))
	totalEvents := 0
	for _, item := range document.Items {
		if err := ctx.Err(); err != nil {
			return nil, err
		}
		id := strings.TrimSpace(item.ID)
		if !isUUIDLike(id) || !strings.EqualFold(strings.TrimSpace(item.GrantPeriodID), strings.TrimSpace(document.Filter.GrantPeriodID)) {
			return nil, errors.New("delegation PDF item is outside the requested grant period")
		}
		if _, exists := seen[id]; exists {
			return nil, errors.New("delegation PDF contains a duplicate delegation")
		}
		seen[id] = struct{}{}
		switch item.Status {
		case "active", "scheduled", "expired", "revoked", "period_closed":
		default:
			return nil, errors.New("delegation PDF item has an invalid derived status")
		}
		totalEvents += len(item.Events)
		if totalEvents > MaxDelegationPDFEvents {
			return nil, errors.New("delegation PDF exceeds the bounded event count")
		}
		fields := []string{
			"ID delegasi: " + id,
			"Periode: " + item.PeriodName + " (" + item.GrantPeriodID + ")",
			"Status: " + item.Status,
			"Pemberi: " + item.GrantorName,
			"Penerima: " + item.DelegateName,
			"Izin: " + strings.Join(item.PermissionCodes, ", "),
			"Cakupan: " + string(item.ScopeType) + " " + item.ScopeLabel,
			"Mulai: " + item.StartsAt.Format("02-01-2006 15:04:05 MST"),
			"Dibuat: " + item.CreatedAt.Format("02-01-2006 15:04:05 MST"),
		}
		if item.EndsAt != nil {
			fields = append(fields, "Berakhir: "+item.EndsAt.Format("02-01-2006 15:04:05 MST"))
		}
		for _, event := range item.Events {
			fields = append(fields, fmt.Sprintf(
				"Riwayat #%d %s | %s | %s | %s",
				event.RevisionNumber, event.EventType,
				event.OccurredAt.Format("02-01-2006 15:04:05 MST"),
				event.ActorName, event.Reason,
			))
		}
		block := make([]string, 0, len(fields)+1)
		for _, field := range fields {
			block = append(block, sanitizeDelegationPDFText(field))
		}
		block = append(block, strings.Repeat("-", 72))
		textBlocks = append(textBlocks, block)
	}
	if len(document.Items) == 0 {
		textBlocks = append(textBlocks, []string{"Tidak ada delegasi untuk filter yang dipilih."})
	}
	totalBytes := 0
	for blockIndex := range textBlocks {
		for lineIndex, line := range textBlocks[blockIndex] {
			clean := sanitizeDelegationPDFText(line)
			textBlocks[blockIndex][lineIndex] = clean
			totalBytes += len(clean)
			if totalBytes > MaxDelegationPDFSourceBytes {
				return nil, errors.New("delegation PDF text exceeds the bounded source size")
			}
		}
	}

	pdf := &gopdf.GoPdf{}
	pdf.Start(gopdf.Config{PageSize: *gopdf.PageSizeA4})
	if err := pdf.AddTTFFontData("oweb-unicode", r.FontData); err != nil {
		return nil, fmt.Errorf("load Unicode PDF font: %w", err)
	}
	if err := pdf.SetFont("oweb-unicode", "", 9); err != nil {
		return nil, fmt.Errorf("select Unicode PDF font: %w", err)
	}
	pdf.AddPage()

	x := delegationPDFLeft
	y := delegationPDFTop
	maxWidth := delegationPDFPageWidth - delegationPDFLeft - delegationPDFRight
	for _, block := range textBlocks {
		if err := ctx.Err(); err != nil {
			return nil, err
		}
		wrappedBlock := make([]string, 0, len(block))
		for _, line := range block {
			wrapped, err := pdf.SplitTextWithWordWrap(line, maxWidth)
			if err != nil {
				return nil, fmt.Errorf("wrap delegation PDF text: %w", err)
			}
			if len(wrapped) == 0 {
				wrapped = []string{""}
			}
			wrappedBlock = append(wrappedBlock, wrapped...)
		}
		remaining := delegationPDFPageHeight - delegationPDFBottom - y
		blockHeight := float64(len(wrappedBlock)) * delegationPDFLineHeight
		pageHeight := delegationPDFPageHeight - delegationPDFTop - delegationPDFBottom
		if blockHeight <= pageHeight && blockHeight > remaining {
			pdf.AddPage()
			y = delegationPDFTop
		}
		for _, part := range wrappedBlock {
			if y+delegationPDFLineHeight > delegationPDFPageHeight-delegationPDFBottom {
				pdf.AddPage()
				y = delegationPDFTop
			}
			pdf.SetXY(x, y)
			if err := pdf.Cell(nil, part); err != nil {
				return nil, fmt.Errorf("write delegation PDF text: %w", err)
			}
			y += delegationPDFLineHeight
		}
	}
	var output bytes.Buffer
	if _, err := pdf.WriteTo(&output); err != nil {
		return nil, fmt.Errorf("encode delegation PDF: %w", err)
	}
	data, err := validateDelegationPDFOutput(output.Bytes())
	if err != nil {
		return nil, err
	}
	if err := validateDelegationPDFContent(ctx, data); err != nil {
		return nil, err
	}
	return data, nil
}

// validateDelegationPDFContent independently parses each generated document
// and fails closed on parser errors or any validation notice, including active
// content, embedded files, and unsupported PDF structures.
func validateDelegationPDFContent(ctx context.Context, data []byte) error {
	report, err := api.ValidateWithReport(ctx, bytes.NewReader(data), model.NewDefaultConfiguration(), nil)
	if err != nil {
		return fmt.Errorf("independent delegation PDF validation failed: %w", err)
	}
	if notices := report.Notices(); len(notices) > 0 {
		return fmt.Errorf("delegation PDF rejected by independent validation: %s", notices[0].Message)
	}
	return nil
}

func validateDelegationPDFOutput(data []byte) ([]byte, error) {
	if len(data) == 0 || len(data) > MaxDelegationPDFOutputBytes {
		return nil, errors.New("delegation PDF output exceeds the bounded output size")
	}
	return data, nil
}

func sanitizeDelegationPDFText(value string) string {
	value = strings.ToValidUTF8(value, "�")
	return strings.Map(func(r rune) rune {
		if r == '\n' || r == '\t' {
			return ' '
		}
		if unicode.IsControl(r) || unicode.Is(unicode.Cf, r) || !utf8.ValidRune(r) {
			return -1
		}
		return r
	}, value)
}
