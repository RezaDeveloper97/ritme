<?php

use Illuminate\Database\Migrations\Migration;
use Illuminate\Database\Schema\Blueprint;
use Illuminate\Support\Facades\Schema;

// Schema-only twin of backend-go/db/migrations/00147_todo_sms.sql: «یادآور پیامکی» on a to-do task (Ritme Plus).
// Written by the Go-only SMS reminder worker. No model here.
return new class extends Migration
{
    public function up(): void
    {
        if (! Schema::hasColumn('todo_tasks', 'sms')) {
            Schema::table('todo_tasks', function (Blueprint $table) {
                $table->boolean('sms')->default(false)->after('remind');
            });
        }
        Schema::create('todo_reminder_sms', function (Blueprint $table) {
            $table->id();
            $table->foreignId('user_id')->constrained()->cascadeOnDelete();
            $table->foreignId('task_id')->constrained('todo_tasks')->cascadeOnDelete();
            $table->string('occurrence', 32); // "Y-m-d HH:MM"
            $table->boolean('sent')->default(false);
            $table->dateTime('sent_at');
            $table->unique(['task_id', 'occurrence']);
            $table->index(['user_id', 'sent_at']);
        });
    }

    public function down(): void
    {
        Schema::dropIfExists('todo_reminder_sms');
        if (Schema::hasColumn('todo_tasks', 'sms')) {
            Schema::table('todo_tasks', function (Blueprint $table) {
                $table->dropColumn('sms');
            });
        }
    }
};
