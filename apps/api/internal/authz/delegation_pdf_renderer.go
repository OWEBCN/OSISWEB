package authz

import (
	"bytes"
	"context"
	"errors"
	"fmt"
	"strings"
	"unicode"
	"unicode/utf8"

	"github.com/signintech/gopdf"
)

const (
	MaxDelegationPDFSourceBytes = 256 * 1024
	MaxDelegationPDFOutputBytes = 8 * 1024 * 1024
	MaxDelegationPDFFontBytes = 16 * 1024 * 1024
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

	textLines := make([]string, 0, len(document.Items)*8+4)
	textLines = append(textLines,
		"OWEB - RIWAYAT DELEGASI",
		"Dibuat: "+document.GeneratedAt.Format("02-01-2006 15:04:05 MST"),
		"Periode: "+document.Filter.GrantPeriodID,
		"Status: "+document.Filter.Status,
	)
	if document.Filter.CreatedFrom != nil {
		textLines = append(textLines, "Dibuat sejak: "+document.Filter.CreatedFrom.Format("02-01-2006 15:04:05 MST"))
	}
	if document.Filter.CreatedUntil != nil {
		textLines = append(textLines, "Dibuat sebelum: "+document.Filter.CreatedUntil.Format("02-01-2006 15:04:05 MST"))
	}
	textLines = append(textLines, strings.Repeat("-", 72))

	totalBytes := 0
	for _, item := range document.Items {
		if err := ctx.Err(); err != nil {
			return nil, err
		}
		fields := []string{
			"ID delegasi: " + item.ID,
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
		for _, field := range fields {
			clean := sanitizeDelegationPDFText(field)
			totalBytes += len(clean)
			if totalBytes > MaxDelegationPDFSourceBytes {
				return nil, errors.New("delegation PDF text exceeds the bounded source size")
			}
			textLines = append(textLines, clean)
		}
		textLines = append(textLines, strings.Repeat("-", 72))
	}
	if len(document.Items) == 0 {
		textLines = append(textLines, "Tidak ada delegasi untuk filter yang dipilih.")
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
	for _, line := range textLines {
		if err := ctx.Err(); err != nil {
			return nil, err
		}
		wrapped, err := pdf.SplitTextWithWordWrap(line, maxWidth)
		if err != nil {
			return nil, fmt.Errorf("wrap delegation PDF text: %w", err)
		}
		if len(wrapped) == 0 {
			wrapped = []string{""}
		}
		for _, part := range wrapped {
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
	if output.Len() == 0 || output.Len() > MaxDelegationPDFOutputBytes {
		return nil, errors.New("delegation PDF output exceeds the bounded output size")
	}
	return output.Bytes(), nil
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
