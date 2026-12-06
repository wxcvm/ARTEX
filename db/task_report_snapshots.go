package db

import (
	"context"
	"crypto/sha256"
	"database/sql"
	"encoding/hex"
	"errors"
	"time"

	"github.com/google/uuid"
)

var ErrReportSnapshotNotFound=errors.New("report snapshot not found")
var ErrReportSnapshotIntegrity=errors.New("report snapshot content digest mismatch")

func reportContentSHA256(payload []byte) string {
	sum := sha256.Sum256(payload)
	return hex.EncodeToString(sum[:])
}

type TaskReportSnapshot struct {
	ID string `json:"id"`
	Name string `json:"name"`
	Format string `json:"format"`
	Scope string `json:"scope"`
	Locale string `json:"locale"`
	TemplateName string `json:"template_name"`
	Size int64 `json:"size"`
	ContentSHA256 string `json:"content_sha256,omitempty"`
	CreatedAt time.Time `json:"created_at"`
}
const reportSnapshotCols=`id,name,format,scope,locale,template_name,octet_length(payload),COALESCE(content_sha256,''),created_at`
func scanReportSnapshot(row interface{Scan(...any)error})(TaskReportSnapshot,error){
	var item TaskReportSnapshot
	err:=row.Scan(&item.ID,&item.Name,&item.Format,&item.Scope,&item.Locale,&item.TemplateName,&item.Size,&item.ContentSHA256,&item.CreatedAt)
	if errors.Is(err,sql.ErrNoRows){err=ErrReportSnapshotNotFound}
	return item,err
}
func(d *DB) SaveTaskReportSnapshot(ctx context.Context,taskID int64,item TaskReportSnapshot,payload []byte)(TaskReportSnapshot,error){
	var out TaskReportSnapshot
	err:=d.WithEvidenceTx(ctx,func(tx *sql.Tx)error{
		if err:=LockTaskEvidenceTx(tx,taskID);err!=nil{return err}
		var err error
		out,err=scanReportSnapshot(tx.QueryRowContext(ctx,`INSERT INTO task_report_snapshots(id,task_id,name,format,scope,locale,template_name,payload,content_sha256)
VALUES($1,$2,$3,$4,$5,$6,$7,$8,$9) RETURNING `+reportSnapshotCols,uuid.NewString(),taskID,item.Name,item.Format,item.Scope,item.Locale,item.TemplateName,payload,reportContentSHA256(payload)))
		return err
	})
	return out,err
}
func(d *DB) ListTaskReportSnapshots(ctx context.Context,taskID int64,offset int)([]TaskReportSnapshot,error){
	rows,err:=d.QueryContext(ctx,"SELECT "+reportSnapshotCols+" FROM task_report_snapshots WHERE task_id=$1 ORDER BY created_at DESC,id LIMIT 50 OFFSET $2",taskID,offset)
	if err!=nil{return nil,err}
	defer rows.Close()
	out:=[]TaskReportSnapshot{}
	for rows.Next(){item,err:=scanReportSnapshot(rows);if err!=nil{return nil,err};out=append(out,item)}
	return out,rows.Err()
}
func(d *DB) ReadTaskReportSnapshot(ctx context.Context,taskID int64,id string)(string,[]byte,error){
	var format string
	var payload []byte
	var digest sql.NullString
	err:=d.QueryRowContext(ctx,"SELECT format,payload,content_sha256 FROM task_report_snapshots WHERE task_id=$1 AND id=$2",taskID,id).Scan(&format,&payload,&digest)
	if errors.Is(err,sql.ErrNoRows){err=ErrReportSnapshotNotFound}
	if err != nil { return "",nil,err }
	// Older archives and snapshots have no trusted original digest.
	if digest.Valid && digest.String != reportContentSHA256(payload) { return "",nil,ErrReportSnapshotIntegrity }
	return format,payload,nil
}
func(d *DB) DeleteTaskReportSnapshot(ctx context.Context,taskID int64,id string)error{
	return d.WithEvidenceTx(ctx,func(tx *sql.Tx)error{
		if err:=LockTaskEvidenceTx(tx,taskID);err!=nil{return err}
		res,err:=tx.ExecContext(ctx,"DELETE FROM task_report_snapshots WHERE task_id=$1 AND id=$2",taskID,id)
		if err!=nil{return err}
		n,err:=res.RowsAffected()
		if err==nil&&n==0{return ErrReportSnapshotNotFound}
		return err
	})
}
func restoreTaskReportSnapshotsTx(tx *sql.Tx,snapshot *TaskArchiveSnapshot)error{
	raw:=snapshot.Tables["task_report_snapshots"]
	rows,err:=decodeArchiveRows(raw)
	if err!=nil{return err}
	for _,row:=range rows{
		tid,ok:=jsonInt64(row["task_id"])
		if !ok||tid!=snapshot.TaskID{return errors.New("archived report belongs to another task")}
	}
	return insertArchiveRows(tx,"task_report_snapshots",raw)
}


// Global list returns metadata only. Archived tasks have their reports in
// their archive package until restore; payloads are never loaded by this query.
type TaskReportLibraryItem struct {
	TaskReportSnapshot
	TaskID string `json:"task_id"`
	TaskName string `json:"task_name"`
}
func(d *DB) ListTaskReportLibrary(ctx context.Context,q,format string,offset int)([]TaskReportLibraryItem,error){
	rows,err:=d.QueryContext(ctx,`SELECT r.id,r.name,r.format,r.scope,r.locale,r.template_name,octet_length(r.payload),COALESCE(r.content_sha256,''),r.created_at,
r.task_id::text,COALESCE(NULLIF(t.name,''),t.description)
FROM task_report_snapshots r JOIN tasks t ON t.id=r.task_id
WHERE ($1='' OR strpos(lower(r.name),lower($1))>0 OR strpos(lower(r.template_name),lower($1))>0
OR strpos(lower(t.name),lower($1))>0 OR strpos(lower(t.description),lower($1))>0 OR t.id::text=$1)
AND ($2='' OR r.format=$2) ORDER BY r.created_at DESC,r.id LIMIT 50 OFFSET $3`,q,format,offset)
	if err!=nil{return nil,err}
	defer rows.Close()
	out:=[]TaskReportLibraryItem{}
	for rows.Next(){
		var item TaskReportLibraryItem
		err:=rows.Scan(&item.ID,&item.Name,&item.Format,&item.Scope,&item.Locale,&item.TemplateName,&item.Size,&item.ContentSHA256,&item.CreatedAt,&item.TaskID,&item.TaskName)
		if err!=nil{return nil,err}
		out=append(out,item)
	}
	return out,rows.Err()
}
