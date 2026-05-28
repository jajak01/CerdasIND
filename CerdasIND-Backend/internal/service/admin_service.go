package service

import (
	"context"
	"fmt"
	"io"
	"strconv"
	"strings"

	"cerdasind-backend/internal/model"
	"cerdasind-backend/internal/repository"
	"github.com/xuri/excelize/v2"
)

type AdminService interface {
	GetAllBundles(ctx context.Context) ([]model.Bundle, error)
	UploadBundle(ctx context.Context, fileReader io.Reader, mapelID int, namaBundle string, waktuMenit int, userID int64) error
	ExportBundle(ctx context.Context, bundleID int64) ([]byte, error)
	UpdateBundleWithExcel(ctx context.Context, bundleID int64, fileReader io.Reader) error
	GetSubmissions(ctx context.Context, status string) ([]map[string]interface{}, error)
	GetSubmissionDetail(ctx context.Context, historyID int64) (map[string]interface{}, error)
	GradeSubmission(ctx context.Context, historyID int64, req model.GradeRequest) error
}

type adminService struct {
	bundleRepo  repository.BundleRepository
	soalRepo    repository.SoalRepository
	historyRepo repository.HistoryRepository
	userRepo    repository.UserRepository
	jenjangRepo repository.JenjangRepository
	mapelRepo   repository.MapelRepository
}

func NewAdminService(
	bundleRepo repository.BundleRepository,
	soalRepo repository.SoalRepository,
	historyRepo repository.HistoryRepository,
	userRepo repository.UserRepository,
	jenjangRepo repository.JenjangRepository,
	mapelRepo repository.MapelRepository,
) AdminService {
	return &adminService{
		bundleRepo:  bundleRepo,
		soalRepo:    soalRepo,
		historyRepo: historyRepo,
		userRepo:    userRepo,
		jenjangRepo: jenjangRepo,
		mapelRepo:   mapelRepo,
	}
}

func (s *adminService) GetAllBundles(ctx context.Context) ([]model.Bundle, error) {
	return s.bundleRepo.FindAll(ctx)
}

func (s *adminService) UploadBundle(ctx context.Context, fileReader io.Reader, dummyMapelID int, dummyNamaBundle string, dummyWaktuMenit int, userID int64) error {
	f, err := excelize.OpenReader(fileReader)
	if err != nil {
		return err
	}
	defer f.Close()

	rows, err := f.GetRows("Sheet1")
	if err != nil {
		return err
	}

	if len(rows) < 2 {
		return fmt.Errorf("file excel kosong atau tidak valid")
	}

	// Read first data row to get Jenjang, Mapel, Bundle Info
	firstDataRow := rows[1]
	if len(firstDataRow) < 4 {
		return fmt.Errorf("baris pertama data tidak lengkap")
	}

	jenjangNama := firstDataRow[0]
	mapelNama := firstDataRow[1]
	bundleNama := firstDataRow[2]
	waktuMenit, _ := strconv.Atoi(firstDataRow[3])

	// 1. Get Jenjang
	jenjang, err := s.jenjangRepo.FindByNama(ctx, jenjangNama)
	if err != nil {
		return fmt.Errorf("jenjang '%s' tidak ditemukan di database", jenjangNama)
	}

	// 2. Get Mapel
	mapel, err := s.mapelRepo.FindByNamaAndJenjang(ctx, mapelNama, jenjang.ID)
	if err != nil {
		return fmt.Errorf("mapel '%s' tidak ditemukan untuk jenjang '%s'", mapelNama, jenjangNama)
	}

	// 3. Create Bundle
	bundle := &model.Bundle{
		MapelID:    mapel.ID,
		NamaBundle: bundleNama,
		WaktuMenit: waktuMenit,
		IsActive:   true,
		CreatedBy:  &userID,
	}

	err = s.bundleRepo.Create(ctx, bundle)
	if err != nil {
		return err
	}

	var soalList []model.Soal
	for i, row := range rows {
		if i == 0 { // Skip header
			continue
		}
		if len(row) < 9 { // Updated index for soal data
			continue
		}

		tipe := model.SoalPG
		if strings.ToLower(row[4]) == "isian_singkat" {
			tipe = model.SoalIsianSingkat
		}

		bobot, _ := strconv.Atoi(row[8])
		if bobot == 0 {
			bobot = 1
		}

		pilihanJSON := model.PilihanJawabanList{}
		if tipe == model.SoalPG && len(row) >= 10 {
			opsi := []string{"A", "B", "C", "D", "E"}
			for j, teks := range row[9:] {
				if j < len(opsi) && teks != "" {
					pilihanJSON = append(pilihanJSON, model.PilihanJawaban{Opsi: opsi[j], Teks: teks})
				}
			}
		}

		soalList = append(soalList, model.Soal{
			BundleID:       bundle.ID,
			TipeSoal:       tipe,
			TeksSoal:       row[5],
			KunciJawaban:   row[6],
			Pembahasan:     row[7],
			BobotNilai:     bobot,
			PilihanJawaban: pilihanJSON,
		})
	}

	return s.soalRepo.BulkCreate(ctx, soalList)
}

func (s *adminService) ExportBundle(ctx context.Context, bundleID int64) ([]byte, error) {
	soalList, err := s.soalRepo.FindByBundleID(ctx, bundleID)
	if err != nil {
		return nil, err
	}

	f := excelize.NewFile()
	sheet := "Sheet1"
	f.SetSheetName("Sheet1", sheet)

	f.SetCellValue(sheet, "A1", "ID Soal")
	f.SetCellValue(sheet, "B1", "Tipe Soal")
	f.SetCellValue(sheet, "C1", "Teks Soal")
	f.SetCellValue(sheet, "D1", "Kunci Jawaban")
	f.SetCellValue(sheet, "E1", "Pembahasan")
	f.SetCellValue(sheet, "F1", "Bobot Nilai")
	f.SetCellValue(sheet, "G1", "Pilihan A")
	f.SetCellValue(sheet, "H1", "Pilihan B")
	f.SetCellValue(sheet, "I1", "Pilihan C")
	f.SetCellValue(sheet, "J1", "Pilihan D")
	f.SetCellValue(sheet, "K1", "Pilihan E")

	for i, s := range soalList {
		rowIdx := i + 2
		f.SetCellValue(sheet, fmt.Sprintf("A%d", rowIdx), s.ID)
		f.SetCellValue(sheet, fmt.Sprintf("B%d", rowIdx), s.TipeSoal)
		f.SetCellValue(sheet, fmt.Sprintf("C%d", rowIdx), s.TeksSoal)
		f.SetCellValue(sheet, fmt.Sprintf("D%d", rowIdx), s.KunciJawaban)
		f.SetCellValue(sheet, fmt.Sprintf("E%d", rowIdx), s.Pembahasan)
		f.SetCellValue(sheet, fmt.Sprintf("F%d", rowIdx), s.BobotNilai)

		if s.TipeSoal == model.SoalPG {
			for j, p := range s.PilihanJawaban {
				col := string(rune('G' + j))
				f.SetCellValue(sheet, fmt.Sprintf("%s%d", col, rowIdx), p.Teks)
			}
		}
	}

	buffer, err := f.WriteToBuffer()
	if err != nil {
		return nil, err
	}

	return buffer.Bytes(), nil
}

func (s *adminService) UpdateBundleWithExcel(ctx context.Context, bundleID int64, fileReader io.Reader) error {
	f, err := excelize.OpenReader(fileReader)
	if err != nil {
		return err
	}
	defer f.Close()

	rows, err := f.GetRows("Sheet1")
	if err != nil {
		return err
	}

	for i, row := range rows {
		if i == 0 {
			continue
		}
		if len(row) < 6 {
			continue
		}

		tipe := model.SoalPG
		if strings.ToLower(row[1]) == "isian_singkat" {
			tipe = model.SoalIsianSingkat
		}

		bobot, _ := strconv.Atoi(row[5])
		if bobot == 0 {
			bobot = 1
		}

		pilihanJSON := model.PilihanJawabanList{}
		if tipe == model.SoalPG && len(row) >= 7 {
			opsi := []string{"A", "B", "C", "D", "E"}
			for j, teks := range row[6:] {
				if j < len(opsi) && teks != "" {
					pilihanJSON = append(pilihanJSON, model.PilihanJawaban{Opsi: opsi[j], Teks: teks})
				}
			}
		}

		soal := &model.Soal{
			BundleID:       bundleID,
			TipeSoal:       tipe,
			TeksSoal:       row[2],
			KunciJawaban:   row[3],
			Pembahasan:     row[4],
			BobotNilai:     bobot,
			PilihanJawaban: pilihanJSON,
		}

		idSoalStr := row[0]
		if idSoalStr != "" {
			idSoal, _ := strconv.ParseInt(idSoalStr, 10, 64)
			soal.ID = idSoal
			_ = s.soalRepo.Update(ctx, soal)
		} else {
			_ = s.soalRepo.BulkCreate(ctx, []model.Soal{*soal})
		}
	}

	return nil
}

func (s *adminService) GetSubmissions(ctx context.Context, status string) ([]map[string]interface{}, error) {
	st := model.StatusMenungguKoreksi
	if status != "" {
		st = model.StatusUjian(status)
	}

	histories, err := s.historyRepo.FindByStatus(ctx, st)
	if err != nil {
		return nil, err
	}

	var res []map[string]interface{}
	for _, h := range histories {
		user, _ := s.userRepo.FindByID(ctx, h.UserID)
		bundle, _ := s.bundleRepo.FindByID(ctx, h.BundleID)

		res = append(res, map[string]interface{}{
			"history_id":     h.ID,
			"username":       user.Username,
			"nama_bundle":    bundle.NamaBundle,
			"status":         h.Status,
			"tanggal_submit": h.WaktuSelesai,
		})
	}

	return res, nil
}

func (s *adminService) GetSubmissionDetail(ctx context.Context, historyID int64) (map[string]interface{}, error) {
	history, err := s.historyRepo.FindByID(ctx, historyID)
	if err != nil {
		return nil, err
	}

	user, _ := s.userRepo.FindByID(ctx, history.UserID)
	soalList, _ := s.soalRepo.FindByBundleID(ctx, history.BundleID)
	soalMap := make(map[int64]model.Soal)
	for _, sl := range soalList {
		soalMap[sl.ID] = sl
	}

	var detailJawaban []map[string]interface{}
	for _, dj := range history.DetailJawaban {
		soal := soalMap[dj.SoalID]
		detailJawaban = append(detailJawaban, map[string]interface{}{
			"soal_id":         dj.SoalID,
			"teks_soal":       soal.TeksSoal,
			"jawaban_peserta": dj.JawabanPeserta,
			"skor_didapat":    dj.SkorDidapat,
			"is_dinilai":      dj.IsDinilai,
		})
	}

	return map[string]interface{}{
		"history_id":     history.ID,
		"username":       user.Username,
		"detail_jawaban": detailJawaban,
	}, nil
}

func (s *adminService) GradeSubmission(ctx context.Context, historyID int64, req model.GradeRequest) error {
	history, err := s.historyRepo.FindByID(ctx, historyID)
	if err != nil {
		return err
	}

	gradeMap := make(map[int64]float64)
	for _, p := range req.PenilaianManual {
		gradeMap[p.SoalID] = p.SkorDiberikan
	}

	var totalSkor float64
	for i, dj := range history.DetailJawaban {
		if skor, ok := gradeMap[dj.SoalID]; ok {
			history.DetailJawaban[i].SkorDidapat = skor
			history.DetailJawaban[i].IsDinilai = true
		}
		totalSkor += history.DetailJawaban[i].SkorDidapat
	}

	history.SkorAkhir = totalSkor
	history.Status = model.StatusSelesai
	return s.historyRepo.Update(ctx, history)
}
