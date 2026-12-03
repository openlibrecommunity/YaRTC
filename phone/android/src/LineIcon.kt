package cc.schizoware.alicertc
import android.graphics.Canvas
import android.graphics.ColorFilter
import android.graphics.Paint
import android.graphics.Path
import android.graphics.PixelFormat
import android.graphics.RectF
import android.graphics.drawable.Drawable

class LineIcon(private val kind:String,private val tint:Int):Drawable(){
 private val p=Paint(Paint.ANTI_ALIAS_FLAG).apply{color=tint;strokeWidth=1.8f;strokeCap=Paint.Cap.ROUND;strokeJoin=Paint.Join.ROUND;style=Paint.Style.STROKE}
 private val path=Path();private val box=RectF()
 private fun line(c:Canvas,x:Float,y:Float,a:Float,b:Float){c.drawLine(x,y,a,b,p)}
 private fun dot(c:Canvas,x:Float,y:Float){c.drawLine(x,y,x+.1f,y,p)}
 private fun round(c:Canvas,l:Float,t:Float,r:Float,b:Float,rad:Float){box.set(l,t,r,b);c.drawRoundRect(box,rad,rad,p)}
 private fun poly(c:Canvas,close:Boolean,vararg v:Float){path.reset();path.moveTo(v[0],v[1]);var i=2;while(i<v.size){path.lineTo(v[i],v[i+1]);i+=2};if(close)path.close();c.drawPath(path,p)}
 override fun draw(canvas:Canvas){
  val b=bounds;if(b.isEmpty)return
  val save=canvas.save();canvas.translate(b.left.toFloat(),b.top.toFloat());canvas.scale(b.width()/24f,b.height()/24f)
  p.style=Paint.Style.STROKE
  when(kind){
   "menu"->{line(canvas,4f,6f,20f,6f);line(canvas,4f,12f,20f,12f);line(canvas,4f,18f,20f,18f)}
   "add"->{line(canvas,12f,5f,12f,19f);line(canvas,5f,12f,19f,12f)}
   "more"->{p.style=Paint.Style.FILL;for(y in floatArrayOf(5f,12f,19f))canvas.drawCircle(12f,y,1.7f,p)}
   "play"->{p.style=Paint.Style.FILL_AND_STROKE;poly(canvas,true,8f,5.5f,18.5f,12f,8f,18.5f)}
   "stop"->{p.style=Paint.Style.FILL_AND_STROKE;round(canvas,7f,7f,17f,17f,1.5f)}
   "server"->{round(canvas,3.5f,4f,20.5f,10.5f,2f);round(canvas,3.5f,13.5f,20.5f,20f,2f);dot(canvas,7.5f,7.25f);dot(canvas,7.5f,16.75f)}
   "account"->{canvas.drawCircle(12f,8f,3.8f,p);path.reset();path.moveTo(5f,20f);path.cubicTo(5f,16.5f,8f,14.5f,12f,14.5f);path.cubicTo(16f,14.5f,19f,16.5f,19f,20f);canvas.drawPath(path,p)}
   "settings"->{canvas.drawCircle(12f,12f,5.5f,p);canvas.drawCircle(12f,12f,2.2f,p);for(i in 0..7){val a=i*Math.PI/4;val c=kotlin.math.cos(a).toFloat();val s=kotlin.math.sin(a).toFloat();line(canvas,12f+5.5f*c,12f+5.5f*s,12f+9f*c,12f+9f*s)}}
   "log"->{round(canvas,5f,3.5f,19f,20.5f,2f);line(canvas,8.5f,9f,15.5f,9f);line(canvas,8.5f,13f,15.5f,13f);line(canvas,8.5f,17f,12.5f,17f)}
   "link"->{val s=canvas.save();canvas.rotate(-45f,12f,12f);round(canvas,2.5f,9f,13.5f,15f,3f);round(canvas,10.5f,9f,21.5f,15f,3f);canvas.restoreToCount(s)}
   "trash"->{line(canvas,4f,6.5f,20f,6.5f);poly(canvas,false,9f,6.5f,9f,4f,15f,4f,15f,6.5f);poly(canvas,false,6f,6.5f,7f,20f,17f,20f,18f,6.5f);line(canvas,10.5f,10.5f,10.5f,16f);line(canvas,13.5f,10.5f,13.5f,16f)}
   "info"->{canvas.drawCircle(12f,12f,9f,p);line(canvas,12f,11f,12f,16.5f);dot(canvas,12f,7.8f)}
   "open"->{poly(canvas,false,11f,5f,5f,5f,5f,19f,19f,19f,19f,13f);line(canvas,10f,14f,19f,5f);poly(canvas,false,14f,5f,19f,5f,19f,10f)}
   "edit"->{poly(canvas,true,4f,20f,5f,15f,16f,4f,20f,8f,9f,19f);line(canvas,13.5f,6.5f,17.5f,10.5f)}
   "check"->{poly(canvas,false,5f,12.5f,10f,17.5f,19f,7f)}
   "qr"->{round(canvas,4f,4f,10f,10f,1f);round(canvas,14f,4f,20f,10f,1f);round(canvas,4f,14f,10f,20f,1f);dot(canvas,14.5f,14.5f);dot(canvas,19.5f,14.5f);dot(canvas,17f,17f);dot(canvas,14.5f,19.5f);dot(canvas,19.5f,19.5f)}
   else->{line(canvas,5f,6f,19f,6f);line(canvas,5f,12f,19f,12f);line(canvas,5f,18f,15f,18f)}
  }
  p.style=Paint.Style.STROKE;canvas.restoreToCount(save)
 }
 override fun setAlpha(alpha:Int){p.alpha=alpha;invalidateSelf()}
 override fun setColorFilter(filter:ColorFilter?){p.colorFilter=filter;invalidateSelf()}
 @Deprecated("Deprecated in Android") override fun getOpacity()=PixelFormat.TRANSLUCENT
}
